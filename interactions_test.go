package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestParsePendingInteractionApprovalAndQuestion(t *testing.T) {
	appr := parsePendingInteraction(map[string]any{
		"interaction_id": "ia-1",
		"status":         "pending",
		"kind":           "approval",
		"request": map[string]any{
			"tool_name": "Bash",
			"action":    "Running command",
			"tool_input_display": map[string]any{
				"command": "echo line1\nline2",
				"cwd":     "H:/proj",
			},
			"approval_detail": map[string]any{"risk": "high", "reason": "写入系统目录"},
		},
	}, "approval", nil)
	_ = appr

	appr = parsePendingInteraction(map[string]any{
		"interaction_id": "ia-1",
		"kind":           "approval",
	}, "approval", map[string]any{
		"tool_name": "Bash",
		"action":    "Running command",
		"tool_input_display": map[string]any{
			"command": "echo line1\nline2",
			"cwd":     "H:/proj",
		},
		"approval_detail": map[string]any{"risk": "high", "reason": "写入系统目录"},
	})
	if appr == nil || appr.ID != "ia-1" || appr.ToolName != "Bash" || appr.Body != "echo line1\nline2" || appr.Cwd != "H:/proj" {
		t.Fatalf("approval parse = %+v", appr)
	}
	if appr.Risk != "high" || appr.RiskReason != "写入系统目录" {
		t.Fatalf("risk parse = %+v", appr)
	}

	qu := parsePendingInteraction(map[string]any{"interaction_id": "iq-1", "kind": "question"}, "question", map[string]any{
		"questions": []any{
			map[string]any{
				"id":           "q_0",
				"question":     "选哪个方案？",
				"header":       "方案",
				"multi_select": true,
				"allow_other":  true,
				"options": []any{
					map[string]any{"id": "opt_0_0", "label": "方案 A", "description": "更快"},
					map[string]any{"id": "opt_0_1", "label": "方案 B"},
				},
			},
		},
	})
	if qu == nil || len(qu.Questions) != 1 {
		t.Fatalf("question parse = %+v", qu)
	}
	q := qu.Questions[0]
	if q.ID != "q_0" || !q.MultiSelect || !q.AllowOther || len(q.Options) != 2 || q.Options[0].ID != "opt_0_0" || q.Options[0].Label != "方案 A" {
		t.Fatalf("question fields = %+v", q)
	}
}

func TestRespondApprovalAndQuestionEndToEndWithMockServer(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, "server.token"), []byte("tok"), 0o600)

	var mu sync.Mutex
	pendingKind := "approval"
	var posted []map[string]any
	returnCode := 0

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/healthz":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.URL.Path == "/api/v1/sessions":
			mu.Lock()
			pk := pendingKind
			mu.Unlock()
			piVal := "none"
			act := "turn"
			if pk == "approval" || pk == "question" {
				piVal = pk
				act = "idle"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"items": []map[string]any{
					{"id": "s1", "title": "测试会话", "cwd": "H:/proj", "activity": act, "pending_interaction": piVal, "updated_at": time.Now().Format(time.RFC3339)},
				}},
			})
		case r.URL.Path == "/api/v1/sessions/s1/interactions" && r.Method == http.MethodGet:
			mu.Lock()
			pk := pendingKind
			mu.Unlock()
			items := []map[string]any{}
			if pk == "approval" {
				items = append(items, map[string]any{
					"interaction_id": "ia-9",
					"status":         "pending",
					"kind":           "approval",
					"request":        map[string]any{"tool_name": "Bash", "action": "rm x", "tool_input_display": map[string]any{"command": "rm x"}},
				})
			} else if pk == "question" {
				items = append(items, map[string]any{
					"interaction_id": "iq-9",
					"status":         "pending",
					"kind":           "question",
					"request": map[string]any{"questions": []any{
						map[string]any{"id": "q_0", "question": "继续吗？", "options": []any{
							map[string]any{"id": "opt_0_0", "label": "继续"},
							map[string]any{"id": "opt_0_1", "label": "停止"},
						}},
					}},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"items": items}})
		case r.URL.Path == "/api/v1/sessions/s1/interactions/ia-9" || r.URL.Path == "/api/v1/sessions/s1/interactions/iq-9":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			posted = append(posted, body)
			code := returnCode
			mu.Unlock()
			if code != 0 {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": "interaction ended", "data": nil})
				return
			}
			outcome := "approved"
			if body["kind"] == "question" {
				outcome = "answered"
			} else if d, _ := body["decision"].(string); d != "approved" {
				outcome = d
			}
			mu.Lock()
			pendingKind = "none"
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "", "data": map[string]any{"outcome": outcome, "ended_at": time.Now().Format(time.RFC3339)}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	m := NewMonitor(t.TempDir(), nil)
	m.mu.Lock()
	m.settings.HomeDir = home
	m.settings.NotifyEnabled = false
	m.mu.Unlock()
	m.sessCollector.setCachedBase(ts.URL)
	m.refreshSessions()

	// 1. Approve with session scope.
	ov := m.GetSessions()
	if ov.ApprovalCount != 1 || ov.Items[0].Pending == nil || ov.Items[0].Pending.ID != "ia-9" || ov.Items[0].Pending.Body != "rm x" {
		t.Fatalf("before approval overview = %+v", ov)
	}
	out, err := m.RespondApproval("s1", "ia-9", "approved", "session", "")
	if err != nil || out != "approved" {
		t.Fatalf("RespondApproval out=%q err=%v", out, err)
	}
	mu.Lock()
	b0 := posted[0]
	mu.Unlock()
	if b0["kind"] != "approval" || b0["decision"] != "approved" || b0["scope"] != "session" {
		t.Fatalf("approval POST body = %+v", b0)
	}
	if got := m.GetSessions().ApprovalCount; got != 0 {
		t.Fatalf("after approval ApprovalCount = %d, want 0 (refreshed immediately)", got)
	}

	// 2. Answer question with option id.
	mu.Lock()
	pendingKind = "question"
	mu.Unlock()
	m.refreshSessions()
	ov = m.GetSessions()
	if ov.QuestionCount != 1 || ov.Items[0].Pending == nil || len(ov.Items[0].Pending.Questions) != 1 {
		t.Fatalf("before question overview = %+v", ov)
	}
	out, err = m.RespondQuestion("s1", "iq-9", map[string]QuestionAnswerInput{
		"q_0": {Kind: "single", OptionID: "opt_0_1"},
	})
	if err != nil || out != "answered" {
		t.Fatalf("RespondQuestion out=%q err=%v", out, err)
	}
	mu.Lock()
	b1 := posted[1]
	mu.Unlock()
	answersMap, _ := b1["answers"].(map[string]any)
	q0Map, _ := answersMap["q_0"].(map[string]any)
	if b1["kind"] != "question" || q0Map["kind"] != "single" || q0Map["option_id"] != "opt_0_1" {
		t.Fatalf("question POST body = %+v", b1)
	}

	// 3. Invalid decision rejected locally without POST.
	mu.Lock()
	cntBefore := len(posted)
	mu.Unlock()
	if _, err := m.RespondApproval("s1", "ia-9", "bogus", "", ""); err == nil {
		t.Fatal("expected error for invalid decision")
	}
	mu.Lock()
	if len(posted) != cntBefore {
		t.Fatal("invalid decision should not make HTTP request")
	}
	mu.Unlock()

	// 4. 40902 ended interaction maps to ErrInteractionGone.
	mu.Lock()
	pendingKind = "approval"
	returnCode = 40902
	mu.Unlock()
	m.refreshSessions()
	_, err = m.RespondApproval("s1", "ia-9", "approved", "", "")
	if !errors.Is(err, ErrInteractionGone) {
		t.Fatalf("want ErrInteractionGone, got %v", err)
	}
}
