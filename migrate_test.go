package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyLegacyDataFiles(t *testing.T) {
	base := t.TempDir()
	oldDir := filepath.Join(base, "Kimi Pulse")
	newDir := filepath.Join(base, "Kimi Glance")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "settings.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "history.json"), []byte(`[{"time":1}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := copyLegacyDataFiles(oldDir, newDir, []string{"settings.json", "history.json", "window-state.json"}); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(newDir, "settings.json"))
	if err != nil || string(got) != `{"theme":"dark"}` {
		t.Fatalf("migrated settings mismatch: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "instance.lock")); !os.IsNotExist(err) {
		t.Fatal("instance.lock must not be migrated")
	}

	if err := os.WriteFile(filepath.Join(oldDir, "settings.json"), []byte(`{"theme":"light"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyLegacyDataFiles(oldDir, newDir, []string{"settings.json"}); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	got, _ = os.ReadFile(filepath.Join(newDir, "settings.json"))
	if string(got) != `{"theme":"dark"}` {
		t.Fatalf("existing new settings must not be overwritten: %q", got)
	}
}
