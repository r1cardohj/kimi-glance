package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeWireLine(t *testing.T, scope, model string, ts int64, inputOther, out, cacheRead int64) string {
	t.Helper()
	rec := map[string]any{
		"type":       "usage.record",
		"usageScope": scope,
		"time":       ts,
		"model":      model,
		"usage": map[string]int64{
			"inputOther":         inputOther,
			"output":             out,
			"inputCacheRead":     cacheRead,
			"inputCacheCreation": 0,
		},
	}
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func TestSessionScannerIncrementalAndSkipsSessionScope(t *testing.T) {
	home := t.TempDir()
	sessionDir := filepath.Join(home, "sessions", "wd_demo_abcdef123456", "session_1")
	mainWire := filepath.Join(sessionDir, "agents", "main", "wire.jsonl")
	subWire := filepath.Join(sessionDir, "agents", "agent-0", "wire.jsonl")
	if err := os.MkdirAll(filepath.Dir(mainWire), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(subWire), 0o755); err != nil {
		t.Fatal(err)
	}

	workDir := "H:/code/my-project"
	idx := fmt.Sprintf(`{"sessionId":"session_1","sessionDir":%q,"workDir":%q}`+"\n", filepath.ToSlash(sessionDir), workDir)
	if err := os.WriteFile(filepath.Join(home, "session_index.jsonl"), []byte(idx), 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UnixMilli()
	line1 := writeWireLine(t, "turn", "kimi-code/k3", now, 100, 50, 200)
	sessionSummary := writeWireLine(t, "session", "kimi-code/k3", now, 9999, 9999, 9999)
	partial := writeWireLine(t, "turn", "kimi-code/k3", now, 500, 10, 0)

	if err := os.WriteFile(mainWire, []byte(line1+sessionSummary+strings.TrimSuffix(partial, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	subLine := writeWireLine(t, "turn", "kimi-code/k3-256k", now, 20, 30, 50)
	if err := os.WriteFile(subWire, []byte(subLine), 0o600); err != nil {
		t.Fatal(err)
	}

	s := NewSessionScanner(home)
	first := s.scan()
	// main: 100+50+200=350, sub: 20+30+50=100 -> 450 tokens, 2 requests (session scope excluded)
	if first.All.Requests != 2 || first.All.TotalTokens != 450 {
		t.Fatalf("first scan = %+v, want 2 requests / 450 tokens", first.All)
	}
	if len(first.Projects) != 1 || first.Projects[0].Project != "my-project" || first.Projects[0].Path != workDir {
		t.Fatalf("projects = %+v", first.Projects)
	}
	if len(first.Models) != 2 {
		t.Fatalf("models = %+v", first.Models)
	}

	// Append partial line completion and one new line.
	f, _ := os.OpenFile(mainWire, os.O_WRONLY|os.O_APPEND, 0o600)
	_, _ = f.WriteString("\n" + writeWireLine(t, "turn", "kimi-code/k3", now, 10, 5, 0))
	_ = f.Close()

	second := s.scan()
	if second.All.Requests != 4 || second.All.TotalTokens != 450+510+15 {
		t.Fatalf("second scan = %+v, want 4 requests / 975 tokens", second.All)
	}

	// Re-scanning with no changes must not duplicate records.
	third := s.scan()
	if third.All.TotalTokens != 975 || third.All.Requests != 4 {
		t.Fatalf("third scan duplicated: %+v", third.All)
	}
}
