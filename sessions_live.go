package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type SessionItem struct {
	ID         string              `json:"id"`
	Title      string              `json:"title"`
	Project    string              `json:"project"`
	Cwd        string              `json:"cwd"`
	Status     string              `json:"status"` // running | approval | question | stopped
	StatusText string              `json:"statusText"`
	Detail     string              `json:"detail"`
	UpdatedAt  int64               `json:"updatedAt"`
	HeldOpen   bool                `json:"heldOpen"`
	Pending    *PendingInteraction `json:"pending"`
}

type SessionOverview struct {
	Items         []SessionItem `json:"items"`
	RunningCount  int           `json:"runningCount"`
	ApprovalCount int           `json:"approvalCount"`
	QuestionCount int           `json:"questionCount"`
	ActiveCount   int           `json:"activeCount"`
	OpenCount     int           `json:"openCount"`
	Source        string        `json:"source"` // local-server | local-files
	FetchedAt     string        `json:"fetchedAt"`
}

type sessionLock struct {
	SessionID string
	Pid       int
	Client    string
}

type SessionCollector struct {
	mu         sync.Mutex
	client     *http.Client
	cachedBase string
}

func NewSessionCollector() *SessionCollector {
	tr := &http.Transport{
		Proxy:               nil, // loopback only, never use system HTTP proxy
		DialContext:         (&net.Dialer{Timeout: 1500 * time.Millisecond}).DialContext,
		MaxIdleConns:        4,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 2 * time.Second,
	}
	return &SessionCollector{
		client: &http.Client{Timeout: 3 * time.Second, Transport: tr},
	}
}

func statusLabel(st string) string {
	switch st {
	case "running":
		return "运行中"
	case "approval":
		return "等待审批"
	case "question":
		return "等待回答"
	default:
		return "已停止"
	}
}

func projectNameOf(cwd string) string {
	norm := strings.TrimRight(strings.ReplaceAll(cwd, "\\", "/"), "/")
	if norm == "" {
		return ""
	}
	if i := strings.LastIndex(norm, "/"); i >= 0 {
		return norm[i+1:]
	}
	return norm
}

func collectSessionLocks(home string) map[string]sessionLock {
	out := make(map[string]sessionLock)
	files, _ := filepath.Glob(filepath.Join(home, "locks", "sessions", "*.lock"))
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var m struct {
			Pid            int    `json:"pid"`
			ClientIdentity string `json:"clientIdentity"`
		}
		_ = json.Unmarshal(data, &m)
		base := strings.TrimSuffix(filepath.Base(p), ".lock")
		if m.Pid > 0 && !processAlive(m.Pid) {
			continue // stale lock left by a killed process
		}
		out[base] = sessionLock{SessionID: base, Pid: m.Pid, Client: m.ClientIdentity}
	}
	return out
}

type serverInstance struct {
	Pid         int    `json:"pid"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	HeartbeatAt int64  `json:"heartbeat_at"`
	Product     string `json:"product"`
}

func findLiveLocalServer(home string, client *http.Client) string {
	instDir := filepath.Join(home, "server", "instances")
	files, _ := filepath.Glob(filepath.Join(instDir, "*.json"))
	var insts []serverInstance
	nowMs := time.Now().UnixMilli()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil || len(data) == 0 || data[0] != '{' {
			continue
		}
		var s serverInstance
		if json.Unmarshal(data, &s) != nil || s.Port <= 0 || s.Port > 65535 {
			continue
		}
		if s.HeartbeatAt > 0 && nowMs-s.HeartbeatAt > 90_000 {
			continue // stale instance file
		}
		if s.Host == "" || s.Host == "0.0.0.0" || s.Host == "::" {
			s.Host = "127.0.0.1"
		}
		insts = append(insts, s)
	}
	sort.Slice(insts, func(i, j int) bool { return insts[i].HeartbeatAt > insts[j].HeartbeatAt })

	tokenBytes, _ := os.ReadFile(filepath.Join(home, "server.token"))
	token := strings.TrimSpace(string(tokenBytes))

	var candidates []string
	for _, s := range insts {
		host := s.Host
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		candidates = append(candidates, fmt.Sprintf("http://%s:%d", host, s.Port))
	}
	// Also include last known rc.json origin if instances dir was empty.
	if len(candidates) == 0 {
		if data, err := os.ReadFile(filepath.Join(home, "server", "rc.json")); err == nil {
			var rc struct {
				LocalOrigin string `json:"local_origin"`
			}
			if json.Unmarshal(data, &rc) == nil && strings.HasPrefix(rc.LocalOrigin, "http://") {
				candidates = append(candidates, rc.LocalOrigin)
			}
		}
	}

	for _, base := range candidates {
		req, err := http.NewRequest(http.MethodGet, base+"/api/v1/healthz", nil)
		if err != nil {
			continue
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err == nil {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return base
			}
		}
	}
	return ""
}

func localGetJSON(client *http.Client, url, token string, out any) bool {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return false
	}
	return json.Unmarshal(data, out) == nil
}

func (c *SessionCollector) collectFromLocalServer(home string, locks map[string]sessionLock, now time.Time) (SessionOverview, bool) {
	base := c.getCachedBase()
	tokBytes, _ := os.ReadFile(filepath.Join(home, "server.token"))
	token := strings.TrimSpace(string(tokBytes))

	var page struct {
		Code int `json:"code"`
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if base != "" {
		if !localGetJSON(c.client, base+"/api/v1/sessions?limit=100", token, &page) {
			base = ""
		}
	}
	if base == "" {
		base = findLiveLocalServer(home, c.client)
		if base == "" || !localGetJSON(c.client, base+"/api/v1/sessions?limit=100", token, &page) {
			return SessionOverview{}, false
		}
	}
	c.setCachedBase(base)

	nowMs := now.UnixMilli()
	const recentWindowMs = 30 * 60 * 1000
	var items []SessionItem
	needInteraction := []int{}

	for _, m := range page.Data.Items {
		id, _ := m["id"].(string)
		if id == "" {
			continue
		}
		if arch, ok := m["archived"].(bool); ok && arch {
			continue
		}
		title, _ := m["title"].(string)
		cwd, _ := m["cwd"].(string)
		if cwd == "" {
			cwd, _ = m["workspace_root"].(string)
		}
		activity, _ := m["activity"].(string)
		pending, _ := m["pending_interaction"].(string)
		lastReason, _ := m["last_turn_reason"].(string)
		busy, _ := m["busy"].(bool)
		updatedMs := parseFlexibleTimeMs(m["updated_at"])

		st := "stopped"
		switch {
		case pending == "approval":
			st = "approval"
		case pending == "question":
			st = "question"
		case activity == "turn" || activity == "running" || busy:
			st = "running"
		}
		_, held := locks[id]
		if st == "stopped" && !held && (updatedMs == 0 || nowMs-updatedMs > recentWindowMs) {
			continue
		}
		detail := defaultSessionDetail(st, lastReason)
		items = append(items, SessionItem{
			ID:         id,
			Title:      fallbackTitle(title, cwd),
			Project:    projectNameOf(cwd),
			Cwd:        cwd,
			Status:     st,
			StatusText: statusLabel(st),
			Detail:     detail,
			UpdatedAt:  updatedMs,
			HeldOpen:   held,
		})
		idx := len(items) - 1
		if st == "approval" || st == "question" {
			needInteraction = append(needInteraction, idx)
		}
	}

	// Fill pending approval / question summaries and full interaction payloads.
	for _, idx := range needInteraction {
		sid := items[idx].ID
		var res struct {
			Data struct {
				Items []map[string]any `json:"items"`
			} `json:"data"`
		}
		if localGetJSON(c.client, base+"/api/v1/sessions/"+sid+"/interactions", token, &res) {
			for _, it := range res.Data.Items {
				state, _ := it["status"].(string)
				if state == "" {
					state, _ = it["state"].(string)
				}
				if state != "" && state != "pending" {
					continue
				}
				kind, _ := it["kind"].(string)
				if kind == "" {
					kind, _ = it["interactionKind"].(string)
				}
				if items[idx].Status == "approval" && kind == "question" {
					continue
				}
				if items[idx].Status == "question" && kind == "approval" {
					continue
				}
				if req, ok := it["request"].(map[string]any); ok {
					summary := summarizeInteractionRequest(req)
					if summary != "" {
						items[idx].Detail = summary
					}
					items[idx].Pending = parsePendingInteraction(it, kind, req)
				}
				break
			}
		}
	}

	return finalizeSessionOverview(items, "local-server", now), true
}

func parseFlexibleTimeMs(v any) int64 {
	if s, ok := v.(string); ok && s != "" {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t.UnixMilli()
		}
	}
	f := numberAsInt64(v)
	if f > 0 && f < 1e11 {
		return f * 1000
	}
	return f
}

func fallbackTitle(title, cwd string) string {
	title = strings.TrimSpace(title)
	if title != "" {
		return title
	}
	p := projectNameOf(cwd)
	if p != "" {
		return p + " 会话"
	}
	return "未命名会话"
}

func defaultSessionDetail(st, lastReason string) string {
	switch st {
	case "running":
		return "正在执行回合"
	case "approval":
		return "有工具调用等待批准"
	case "question":
		return "等待用户回答问题"
	default:
		switch lastReason {
		case "cancelled":
			return "上轮已取消"
		case "failed":
			return "上轮异常结束"
		default:
			return "空闲 / 已完成"
		}
	}
}

func summarizeInteractionRequest(req map[string]any) string {
	pickStr := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	tool := pickStr(req, "tool_name", "toolName", "tool", "name")
	action := pickStr(req, "action")
	var inner map[string]any
	for _, k := range []string{"tool_input_display", "toolInputDisplay", "tool_input", "toolInput", "input", "args", "arguments"} {
		if m, ok := req[k].(map[string]any); ok {
			inner = m
			break
		}
	}
	sub := action
	if inner != nil {
		if v := pickStr(inner, "command", "file_path", "filePath", "path", "pattern", "query", "description"); v != "" {
			sub = v
		} else if sub == "" {
			sub = pickStr(inner, "prompt", "message")
		}
	}
	sub = strings.Join(strings.Fields(sub), " ")
	if len([]rune(sub)) > 72 {
		sub = string([]rune(sub)[:72]) + "…"
	}
	switch {
	case tool != "" && sub != "":
		return tool + " · " + sub
	case tool != "":
		return tool
	default:
		return sub
	}
}

func statusRank(st string) int {
	switch st {
	case "approval":
		return 0
	case "question":
		return 1
	case "running":
		return 2
	default:
		return 3
	}
}

func finalizeSessionOverview(items []SessionItem, source string, now time.Time) SessionOverview {
	sort.SliceStable(items, func(i, j int) bool {
		ri, rj := statusRank(items[i].Status), statusRank(items[j].Status)
		if ri != rj {
			return ri < rj
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	// Always keep all live running/approval/question sessions; cap recent stopped rows.
	liveItems := make([]SessionItem, 0, len(items))
	stoppedItems := make([]SessionItem, 0, 8)
	for _, it := range items {
		if it.Status == "stopped" {
			stoppedItems = append(stoppedItems, it)
		} else {
			liveItems = append(liveItems, it)
		}
	}
	if len(stoppedItems) > 6 {
		stoppedItems = stoppedItems[:6]
	}
	merged := append(liveItems, stoppedItems...)
	if len(merged) > 12 {
		merged = merged[:12]
	}
	if merged == nil {
		merged = []SessionItem{}
	}
	ov := SessionOverview{
		Items:     merged,
		Source:    source,
		FetchedAt: now.Format(time.RFC3339),
		OpenCount: len(merged),
	}
	for _, it := range merged {
		switch it.Status {
		case "running":
			ov.RunningCount++
		case "approval":
			ov.ApprovalCount++
		case "question":
			ov.QuestionCount++
		}
	}
	ov.ActiveCount = ov.RunningCount + ov.ApprovalCount + ov.QuestionCount
	return ov
}

func (c *SessionCollector) Collect(home string, now time.Time) SessionOverview {
	locks := collectSessionLocks(home)
	if ov, ok := c.collectFromLocalServer(home, locks, now); ok {
		return ov
	}
	return collectSessionsFromFiles(home, locks, now)
}

// --- File fallback (used when no local HTTP server is running, e.g. pure CLI) ---

type wireTailState struct {
	turnRunning    bool
	lastTurnMs     int64
	endReason      string
	pendingOrder   []string
	pendingKinds   map[string]string
	pendingDetails map[string]string
}

func parseWireTailState(data []byte, nowMs int64) wireTailState {
	st := wireTailState{
		pendingKinds:   make(map[string]string),
		pendingDetails: make(map[string]string),
	}
	addPending := func(id, kind, detail string) {
		if id == "" {
			return
		}
		if _, exists := st.pendingKinds[id]; !exists {
			st.pendingOrder = append(st.pendingOrder, id)
		}
		st.pendingKinds[id] = kind
		st.pendingDetails[id] = detail
	}
	delPending := func(id string) {
		delete(st.pendingKinds, id)
	}

	for _, line := range bytes.Split(data, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var m map[string]any
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		typ, _ := m["type"].(string)
		ts := numberAsInt64(m["time"])
		switch typ {
		case "turn.prompt", "turn.started", "prompt.submitted":
			st.turnRunning = true
			st.lastTurnMs = ts
		case "turn.ended", "prompt.completed", "prompt.aborted", "turn.cancel":
			st.turnRunning = false
			st.lastTurnMs = ts
			if r, ok := m["reason"].(string); ok {
				st.endReason = r
			} else if typ == "prompt.aborted" || typ == "turn.cancel" {
				st.endReason = "cancelled"
			}
		case "interaction.request":
			id, _ := m["id"].(string)
			if id == "" {
				id, _ = m["requestId"].(string)
			}
			kind, _ := m["kind"].(string)
			detail := ""
			if req, ok := m["request"].(map[string]any); ok {
				detail = summarizeInteractionRequest(req)
			}
			addPending(id, kind, detail)
		case "interaction.resolved":
			id, _ := m["id"].(string)
			if id == "" {
				id, _ = m["requestId"].(string)
			}
			delPending(id)
		case "permission.approval.requested":
			id := numberAsInt64(m["requestId"])
			sid := fmt.Sprint(id)
			if s, ok := m["requestId"].(string); ok {
				sid = s
			}
			if sid == "0" || sid == "<nil>" {
				sid, _ = m["approvalId"].(string)
			}
			addPending(sid, "approval", "")
		case "permission.approval.resolved":
			sid := ""
			if s, ok := m["requestId"].(string); ok {
				sid = s
			} else if m["requestId"] != nil {
				sid = fmt.Sprint(numberAsInt64(m["requestId"]))
			}
			delPending(sid)
		}
	}
	_ = nowMs
	return st
}

func readFileTail(path string, maxBytes int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	size := info.Size()
	start := int64(0)
	if size > maxBytes {
		start = size - maxBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(f, size-start))
	if start > 0 {
		if idx := bytes.IndexByte(data, '\n'); idx >= 0 {
			data = data[idx+1:]
		}
	}
	return data
}

func collectSessionsFromFiles(home string, locks map[string]sessionLock, now time.Time) SessionOverview {
	nowMs := now.UnixMilli()
	const recentWindowMs = 30 * 60 * 1000
	candidates := map[string]bool{} // sessionDir -> true

	// Map session ID -> sessionDir via session_index.jsonl.
	indexMap := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(home, "session_index.jsonl")); err == nil {
		for _, line := range bytes.Split(data, []byte{'\n'}) {
			var row struct {
				SessionID  string `json:"sessionId"`
				SessionDir string `json:"sessionDir"`
			}
			if json.Unmarshal(line, &row) == nil && row.SessionID != "" {
				indexMap[row.SessionID] = row.SessionDir
			}
		}
	}
	for id := range locks {
		if dir, ok := indexMap[id]; ok {
			candidates[filepath.FromSlash(dir)] = true
		} else {
			if dirs, _ := filepath.Glob(filepath.Join(home, "sessions", "*", id)); len(dirs) > 0 {
				candidates[dirs[0]] = true
			}
		}
	}
	// Also scan top-level session dirs with recent activity.
	groups, _ := filepath.Glob(filepath.Join(home, "sessions", "*"))
	for _, g := range groups {
		subs, _ := filepath.Glob(filepath.Join(g, "session_*"))
		for _, d := range subs {
			info, err := os.Stat(filepath.Join(d, "state.json"))
			if err == nil && nowMs-info.ModTime().UnixMilli() <= recentWindowMs {
				candidates[d] = true
			}
		}
	}

	var items []SessionItem
	for dir := range candidates {
		id := filepath.Base(dir)
		stData, err := os.ReadFile(filepath.Join(dir, "state.json"))
		if err != nil {
			continue
		}
		var meta struct {
			Title          string `json:"title"`
			Cwd            string `json:"cwd"`
			UpdatedAt      int64  `json:"updatedAt"`
			Archived       bool   `json:"archived"`
			LastTurnReason string `json:"lastTurnReason"`
		}
		_ = json.Unmarshal(stData, &meta)
		if meta.Archived {
			continue
		}
		_, held := locks[id]
		tail := readFileTail(filepath.Join(dir, "agents", "main", "wire.jsonl"), 128*1024)
		ws := parseWireTailState(tail, nowMs)

		st := "stopped"
		detail := defaultSessionDetail("stopped", meta.LastTurnReason)
		// First pending approval, then question.
		hasApproval := false
		firstDetail := ""
		for _, pid := range ws.pendingOrder {
			kind, ok := ws.pendingKinds[pid]
			if !ok {
				continue
			}
			if kind == "approval" || kind == "user_tool" {
				hasApproval = true
				if firstDetail == "" {
					firstDetail = ws.pendingDetails[pid]
				}
			}
		}
		firstQuestionDetail := ""
		for _, pid := range ws.pendingOrder {
			if ws.pendingKinds[pid] == "question" {
				if firstQuestionDetail == "" {
					firstQuestionDetail = ws.pendingDetails[pid]
				}
			}
		}

		updated := meta.UpdatedAt
		if ws.lastTurnMs > updated {
			updated = ws.lastTurnMs
		}
		switch {
		case hasApproval:
			st = "approval"
			if firstDetail == "" {
				firstDetail = defaultSessionDetail("approval", "")
			}
			detail = firstDetail
		case firstQuestionDetail != "" || len(ws.pendingKinds) > 0:
			st = "question"
			if firstQuestionDetail != "" {
				detail = firstQuestionDetail
			} else {
				detail = defaultSessionDetail("question", "")
			}
		case ws.turnRunning && nowMs-ws.lastTurnMs < 15*60*1000:
			st = "running"
			detail = defaultSessionDetail("running", "")
			if updated < ws.lastTurnMs {
				updated = ws.lastTurnMs
			}
		default:
			if ws.endReason != "" {
				detail = defaultSessionDetail("stopped", ws.endReason)
			}
			if st == "stopped" && !held && (updated == 0 || nowMs-updated > recentWindowMs) {
				continue
			}
		}

		items = append(items, SessionItem{
			ID:         id,
			Title:      fallbackTitle(meta.Title, meta.Cwd),
			Project:    projectNameOf(meta.Cwd),
			Cwd:        meta.Cwd,
			Status:     st,
			StatusText: statusLabel(st),
			Detail:     detail,
			UpdatedAt:  updated,
			HeldOpen:   held,
		})
	}
	return finalizeSessionOverview(items, "local-files", now)
}
