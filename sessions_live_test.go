package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseWireTailStateTurnAndApprovals(t *testing.T) {
	now := time.Now().UnixMilli()
	lines := []string{
		`{"type":"turn.prompt","time":` + itoa(now-20000) + `,"input":"hi"}`,
		`{"type":"interaction.request","id":"req1","kind":"approval","time":` + itoa(now-15000) + `,"request":{"tool_name":"Bash","action":"ls -la"}}`,
		`{"type":"interaction.request","id":"req2","kind":"approval","time":` + itoa(now-12000) + `,"request":{"tool_name":"Edit"}}`,
		`{"type":"interaction.resolved","id":"req1","time":` + itoa(now-10000) + `}`,
	}
	st := parseWireTailState([]byte(strings.Join(lines, "\n")+"\n"), now)
	if !st.turnRunning {
		t.Fatal("turn should still be running after prompt without turn.ended")
	}
	if len(st.pendingKinds) != 1 || st.pendingKinds["req2"] != "approval" {
		t.Fatalf("pendingKinds = %+v, want only req2", st.pendingKinds)
	}

	st2 := parseWireTailState([]byte(strings.Join(lines, "\n")+"\n"+`{"type":"turn.ended","time":`+itoa(now-1000)+`,"reason":"completed"}`+"\n"), now)
	if st2.turnRunning || st2.endReason != "completed" {
		t.Fatalf("turn should be ended completed: %+v", st2)
	}
}

func TestCollectFromLocalServerStatuses(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, "server.token"), []byte("secret-tok"), 0o600)
	now := time.Now()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/sessions":
			out := map[string]any{
				"code": 0,
				"data": map[string]any{"items": []map[string]any{
					{"id": "s1", "title": "审批会话", "cwd": "H:/proj/a", "activity": "idle", "pending_interaction": "approval", "updated_at": now.Format(time.RFC3339), "archived": false},
					{"id": "s2", "title": "运行会话", "cwd": "H:/proj/b", "activity": "turn", "pending_interaction": "none", "updated_at": now.Add(-1 * time.Minute).Format(time.RFC3339), "archived": false},
					{"id": "s3", "title": "空闲会话", "cwd": "H:/proj/c", "activity": "idle", "pending_interaction": "none", "updated_at": now.Add(-10 * time.Minute).Format(time.RFC3339), "archived": false},
					{"id": "s4", "title": "很久以前", "cwd": "H:/proj/d", "activity": "idle", "pending_interaction": "none", "updated_at": now.Add(-3 * time.Hour).Format(time.RFC3339), "archived": false},
					{"id": "s5", "title": "已归档", "cwd": "H:/proj/e", "activity": "turn", "pending_interaction": "none", "archived": true},
				}},
			}
			_ = json.NewEncoder(w).Encode(out)
		case "/api/v1/sessions/s1/interactions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"items": []map[string]any{
					{"state": "pending", "interactionKind": "approval", "request": map[string]any{"tool_name": "Bash", "action": "go build ./..."}},
				}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := NewSessionCollector()
	c.cachedBase = ts.URL
	ov, ok := c.collectFromLocalServer(home, map[string]sessionLock{}, now)
	if !ok {
		t.Fatal("collectFromLocalServer failed")
	}
	byID := map[string]SessionItem{}
	for _, it := range ov.Items {
		byID[it.ID] = it
	}
	if len(byID) != 3 {
		t.Fatalf("items count = %d (%+v), want 3 (s4 old & s5 archived excluded)", len(byID), ov.Items)
	}
	if byID["s1"].Status != "approval" || byID["s1"].StatusText != "等待审批" || !strings.Contains(byID["s1"].Detail, "go build") {
		t.Errorf("s1 = %+v, want approval with command detail", byID["s1"])
	}
	if byID["s2"].Status != "running" || byID["s2"].StatusText != "运行中" {
		t.Errorf("s2 = %+v, want running", byID["s2"])
	}
	if byID["s3"].Status != "stopped" || byID["s3"].StatusText != "已停止" {
		t.Errorf("s3 = %+v, want stopped", byID["s3"])
	}
	// Approval must be sorted first.
	if len(ov.Items) > 0 && ov.Items[0].ID != "s1" {
		t.Errorf("first item = %s, want approval session s1 first", ov.Items[0].ID)
	}
	if ov.ApprovalCount != 1 || ov.RunningCount != 1 || ov.ActiveCount != 2 {
		t.Errorf("counts = %+v", ov)
	}
}

func TestCollectSessionLocksSkipsDeadPID(t *testing.T) {
	home := t.TempDir()
	lockDir := filepath.Join(home, "locks", "sessions")
	_ = os.MkdirAll(lockDir, 0o700)

	// Start a process and let it exit so its PID is guaranteed dead.
	cmd := exec.Command("go", "version")
	if err := cmd.Run(); err != nil {
		t.Skip("cannot run go version helper:", err)
	}
	deadPid := cmd.Process.Pid

	stale := `{"pid":` + itoa(int64(deadPid)) + `,"clientIdentity":"test"}`
	_ = os.WriteFile(filepath.Join(lockDir, "session_dead.lock"), []byte(stale), 0o600)
	locks := collectSessionLocks(home)
	if _, ok := locks["session_dead"]; ok {
		t.Fatalf("dead pid %d lock should be ignored", deadPid)
	}
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestCollectSessionsFromFilesFallback(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "wd_test_abc", "session_run1")
	_ = os.MkdirAll(filepath.Join(dir, "agents", "main"), 0o755)
	now := time.Now()
	st := map[string]any{"title": "CLI会话", "cwd": "H:/cli/proj", "updatedAt": now.UnixMilli()}
	b, _ := json.Marshal(st)
	_ = os.WriteFile(filepath.Join(dir, "state.json"), b, 0o600)
	wire := `{"type":"turn.prompt","time":` + itoa(now.UnixMilli()-3000) + `}` + "\n" +
		`{"type":"interaction.request","id":"r1","kind":"approval","time":` + itoa(now.UnixMilli()-1000) + `,"request":{"tool_name":"Bash","action":"npm test"}}` + "\n"
	_ = os.WriteFile(filepath.Join(dir, "agents", "main", "wire.jsonl"), []byte(wire), 0o600)

	ov := collectSessionsFromFiles(home, map[string]sessionLock{}, now)
	if len(ov.Items) != 1 || ov.Items[0].Status != "approval" || !strings.Contains(ov.Items[0].Detail, "npm test") {
		t.Fatalf("fallback items = %+v", ov.Items)
	}
	if ov.Source != "local-files" || ov.ApprovalCount != 1 {
		t.Fatalf("fallback ov = %+v", ov)
	}
}
