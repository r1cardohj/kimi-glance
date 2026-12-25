package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicAndroidConfigNeverReturnsTokens(t *testing.T) {
	raw := `{"region":"mainland-cn","theme":"dark","intervalMinutes":15,"showSessions":true,"accessToken":"secret-access-token","refreshToken":"secret-refresh-token","accountName":"Tester"}`
	cfg, err := publicAndroidConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LoggedIn || cfg.AccountName != "Tester" || cfg.Theme != "dark" {
		t.Fatalf("unexpected public config: %+v", cfg)
	}
	encoded, _ := json.Marshal(cfg)
	text := string(encoded)
	if strings.Contains(text, "secret-access-token") || strings.Contains(text, "secret-refresh-token") || strings.Contains(text, "accessToken") {
		t.Fatalf("token leaked to public config: %s", text)
	}
}
