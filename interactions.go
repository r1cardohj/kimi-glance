package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrInteractionGone = errors.New("该请求已被处理、取消或超时")

type ApprovalOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type QuestionOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type PendingQuestion struct {
	ID          string           `json:"id"`
	Question    string           `json:"question"`
	Header      string           `json:"header"`
	Body        string           `json:"body"`
	MultiSelect bool             `json:"multiSelect"`
	AllowOther  bool             `json:"allowOther"`
	OtherLabel  string           `json:"otherLabel"`
	Options     []QuestionOption `json:"options"`
}

type PendingInteraction struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"` // approval | question
	ToolName    string            `json:"toolName"`
	Action      string            `json:"action"`
	Body        string            `json:"body"`
	Cwd         string            `json:"cwd"`
	Risk        string            `json:"risk"`
	RiskReason  string            `json:"riskReason"`
	Options     []ApprovalOption  `json:"options"`
	Questions   []PendingQuestion `json:"questions"`
	ExpiresAtMs int64             `json:"expiresAtMs"`
}

type QuestionAnswerInput struct {
	Kind      string   `json:"kind"` // single | multi | other | multi_with_other | skipped
	OptionID  string   `json:"optionId"`
	OptionIDs []string `json:"optionIds"`
	Text      string   `json:"text"`
	OtherText string   `json:"otherText"`
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func boolField(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if b, ok := m[k].(bool); ok {
			return b
		}
	}
	return false
}

func subMap(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		if sub, ok := m[k].(map[string]any); ok {
			return sub
		}
	}
	return nil
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "\n…（内容过长已截断）"
	}
	return s
}

func approvalBodyText(req map[string]any) (body, cwd string) {
	disp := subMap(req, "tool_input_display", "toolInputDisplay", "display")
	if disp != nil {
		cwd = strField(disp, "cwd", "work_dir", "workDir")
		if cmd := strField(disp, "command"); cmd != "" {
			return cmd, cwd
		}
		path := strField(disp, "file_path", "filePath", "path")
		if content, ok := disp["content"].(string); ok && strings.TrimSpace(content) != "" {
			if path != "" {
				return path + "\n\n" + truncateRunes(content, 3000), cwd
			}
			return truncateRunes(content, 3000), cwd
		}
		oldS := strField(disp, "old_string", "oldString")
		newS := strField(disp, "new_string", "newString")
		if oldS != "" || newS != "" {
			text := ""
			if oldS != "" {
				text += "- " + strings.ReplaceAll(oldS, "\n", "\n- ") + "\n"
			}
			if newS != "" {
				text += "+ " + strings.ReplaceAll(newS, "\n", "\n+ ")
			}
			if path != "" {
				text = path + "\n\n" + text
			}
			return text, cwd
		}
		for _, k := range []string{"plan", "text", "pattern", "query", "url", "prompt", "description"} {
			if s, ok := disp[k].(string); ok && strings.TrimSpace(s) != "" {
				if path != "" && k != "file_path" {
					return path + "\n" + s, cwd
				}
				return s, cwd
			}
		}
		if path != "" {
			return path, cwd
		}
	}
	for _, k := range []string{"tool_input_display", "toolInputDisplay"} {
		if s, ok := req[k].(string); ok && strings.TrimSpace(s) != "" {
			return truncateRunes(s, 8000), cwd
		}
	}
	return truncateRunes(strField(req, "action"), 4000), cwd
}

func parseApprovalOptions(req map[string]any) []ApprovalOption {
	candidates := []any{req["options"]}
	if disp := subMap(req, "tool_input_display", "toolInputDisplay"); disp != nil {
		candidates = append(candidates, disp["options"])
	}
	for _, c := range candidates {
		arr, ok := c.([]any)
		if !ok || len(arr) == 0 {
			continue
		}
		var out []ApprovalOption
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				label := strField(m, "label", "selected_label", "name")
				if label != "" {
					out = append(out, ApprovalOption{Label: label, Description: strField(m, "description")})
				}
			} else if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, ApprovalOption{Label: strings.TrimSpace(s)})
			}
		}
		if len(out) > 4 {
			out = out[:4]
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func parsePendingInteraction(it map[string]any, kind string, req map[string]any) *PendingInteraction {
	id := strField(it, "interaction_id", "id")
	if id == "" {
		id = strField(req, "id")
	}
	if kind != "question" {
		kind = "approval"
	}
	pi := &PendingInteraction{ID: id, Kind: kind, Questions: []PendingQuestion{}, Options: []ApprovalOption{}}

	if kind == "question" {
		qs, _ := req["questions"].([]any)
		for i, raw := range qs {
			if i >= 4 {
				break
			}
			qm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			qid := strField(qm, "id")
			if qid == "" {
				qid = fmt.Sprintf("q_%d", i)
			}
			pq := PendingQuestion{
				ID:          qid,
				Question:    strField(qm, "question"),
				Header:      strField(qm, "header"),
				Body:        strField(qm, "body"),
				MultiSelect: boolField(qm, "multi_select", "multiSelect"),
				AllowOther:  boolField(qm, "allow_other", "allowOther"),
				OtherLabel:  strField(qm, "other_label", "otherLabel"),
				Options:     []QuestionOption{},
			}
			opts, _ := qm["options"].([]any)
			for j, oraw := range opts {
				om, ok := oraw.(map[string]any)
				if !ok {
					continue
				}
				label := strField(om, "label")
				oid := strField(om, "id")
				if oid == "" {
					oid = label
				}
				if label == "" {
					label = fmt.Sprintf("选项 %d", j+1)
				}
				pq.Options = append(pq.Options, QuestionOption{ID: oid, Label: label, Description: strField(om, "description")})
			}
			if pq.Question != "" {
				pi.Questions = append(pi.Questions, pq)
			}
		}
		return pi
	}

	pi.ToolName = strField(req, "tool_name", "toolName", "tool")
	pi.Action = strField(req, "action")
	pi.Body, pi.Cwd = approvalBodyText(req)
	if detail := subMap(req, "approval_detail", "approvalDetail"); detail != nil {
		pi.Risk = strField(detail, "risk")
		pi.RiskReason = strField(detail, "reason")
	}
	if exp := req["expires_at"]; exp != nil {
		pi.ExpiresAtMs = parseFlexibleTimeMs(exp)
	}
	if opts := parseApprovalOptions(req); opts != nil {
		pi.Options = opts
	}
	return pi
}

func (c *SessionCollector) getCachedBase() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cachedBase
}

func (c *SessionCollector) setCachedBase(base string) {
	c.mu.Lock()
	c.cachedBase = base
	c.mu.Unlock()
}

func localTokenForHome(home string) string {
	b, _ := os.ReadFile(filepath.Join(home, "server.token"))
	return strings.TrimSpace(string(b))
}

func localHealthOK(client *http.Client, base, token string) bool {
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/healthz", nil)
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
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

func (c *SessionCollector) resolveServerBase(home string) (string, string) {
	token := localTokenForHome(home)
	if base := c.getCachedBase(); base != "" && localHealthOK(c.client, base, token) {
		return base, token
	}
	base := findLiveLocalServer(home, c.client)
	if base != "" {
		c.setCachedBase(base)
	}
	return base, token
}

func postInteractionJSON(client *http.Client, base, token, sessionID, interactionID string, payload map[string]any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	endpoint := strings.TrimRight(base, "/") + "/api/v1/sessions/" + url.PathEscape(sessionID) + "/interactions/" + url.PathEscape(interactionID)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	postClient := &http.Client{Transport: client.Transport, Timeout: 10 * time.Second}
	resp, err := postClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("无法连接本地 Kimi Code 服务：%v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var env struct {
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
		Data    any    `json:"data"`
		Outcome string `json:"outcome"`
	}
	_ = json.Unmarshal(data, &env)

	isGone := env.Code == 40902 || env.Code == 40404 || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict
	if isGone {
		return "", ErrInteractionGone
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || env.Code != 0 {
		msg := strings.TrimSpace(env.Msg)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		r := []rune(msg)
		if len(r) > 160 {
			msg = string(r[:160])
		}
		return "", errors.New(msg)
	}

	if m, ok := env.Data.(map[string]any); ok {
		if o, ok := m["outcome"].(string); ok {
			return o, nil
		}
	}
	return env.Outcome, nil
}

func (m *Monitor) respondViaLocalServer(sessionID, interactionID string, payload map[string]any) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	interactionID = strings.TrimSpace(interactionID)
	if sessionID == "" || interactionID == "" || len(sessionID) > 200 || len(interactionID) > 200 {
		return "", errors.New("会话或交互 ID 无效")
	}
	home := resolveKimiHome(m.getSettings().HomeDir)
	base, token := m.sessCollector.resolveServerBase(home)
	if base == "" {
		return "", errors.New("未检测到 Kimi Code 本地服务，无法远程提交操作")
	}
	outcome, err := postInteractionJSON(m.sessCollector.client, base, token, sessionID, interactionID, payload)
	if err != nil {
		go m.refreshSessions()
		if errors.Is(err, ErrInteractionGone) {
			return "", ErrInteractionGone
		}
		return "", err
	}
	m.refreshSessions()
	return outcome, nil
}

// RespondApproval approves, rejects or cancels a pending tool approval via the local Kimi Code server.
func (m *Monitor) RespondApproval(sessionID, interactionID, decision, scope, selectedLabel string) (string, error) {
	switch decision {
	case "approved", "rejected", "cancelled":
	default:
		return "", errors.New("不支持的审批决定：" + decision)
	}
	if scope != "" && scope != "session" {
		return "", errors.New("不支持的作用范围：" + scope)
	}
	payload := map[string]any{
		"kind":     "approval",
		"decision": decision,
	}
	if scope != "" {
		payload["scope"] = scope
	}
	if label := strings.TrimSpace(selectedLabel); label != "" {
		if len([]rune(label)) > 300 {
			return "", errors.New("选项文字过长")
		}
		payload["selected_label"] = label
	}
	return m.respondViaLocalServer(sessionID, interactionID, payload)
}

// RespondQuestion submits answers for a pending question interaction.
func (m *Monitor) RespondQuestion(sessionID, interactionID string, answers map[string]QuestionAnswerInput) (string, error) {
	if len(answers) == 0 || len(answers) > 8 {
		return "", errors.New("答案数量无效")
	}
	mapped := make(map[string]any, len(answers))
	for qid, a := range answers {
		qid = strings.TrimSpace(qid)
		if qid == "" || len(qid) > 300 {
			return "", errors.New("问题 ID 无效")
		}
		switch a.Kind {
		case "single":
			oid := strings.TrimSpace(a.OptionID)
			if oid == "" {
				return "", errors.New("未选择选项")
			}
			mapped[qid] = map[string]any{"kind": "single", "option_id": oid}
		case "multi":
			if len(a.OptionIDs) == 0 || len(a.OptionIDs) > 16 {
				return "", errors.New("多选题至少选择一项")
			}
			ids := make([]string, 0, len(a.OptionIDs))
			for _, s := range a.OptionIDs {
				if s = strings.TrimSpace(s); s != "" {
					ids = append(ids, s)
				}
			}
			if len(ids) == 0 {
				return "", errors.New("多选题至少选择一项")
			}
			mapped[qid] = map[string]any{"kind": "multi", "option_ids": ids}
		case "other":
			if strings.TrimSpace(a.Text) == "" {
				return "", errors.New("自定义答案不能为空")
			}
			mapped[qid] = map[string]any{"kind": "other", "text": truncateRunes(a.Text, 4000)}
		case "multi_with_other":
			ids := make([]string, 0, len(a.OptionIDs))
			for _, s := range a.OptionIDs {
				if s = strings.TrimSpace(s); s != "" {
					ids = append(ids, s)
				}
			}
			if strings.TrimSpace(a.OtherText) == "" && len(ids) == 0 {
				return "", errors.New("请填写自定义内容或选择选项")
			}
			if len(ids) > 0 && strings.TrimSpace(a.OtherText) != "" {
				mapped[qid] = map[string]any{"kind": "multi_with_other", "option_ids": ids, "other_text": truncateRunes(a.OtherText, 4000)}
			} else if len(ids) > 0 {
				mapped[qid] = map[string]any{"kind": "multi", "option_ids": ids}
			} else {
				mapped[qid] = map[string]any{"kind": "other", "text": truncateRunes(a.OtherText, 4000)}
			}
		case "skipped":
			mapped[qid] = map[string]any{"kind": "skipped"}
		default:
			return "", errors.New("不支持的回答类型：" + a.Kind)
		}
	}
	payload := map[string]any{
		"kind":    "question",
		"answers": mapped,
		"method":  "click",
	}
	return m.respondViaLocalServer(sessionID, interactionID, payload)
}
