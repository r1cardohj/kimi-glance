package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTokenManagerRefreshesExpiredCredentialAndPreservesFields(t *testing.T) {
	home := t.TempDir()
	credDir := filepath.Join(home, "credentials")
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		t.Fatal(err)
	}
	credPath := filepath.Join(credDir, "kimi-code.json")
	old := map[string]any{
		"access_token":  "old-access",
		"refresh_token": "old-refresh",
		"expires_at":    time.Now().Add(-time.Minute).Unix(),
		"token_type":    "Bearer",
		"scope":         "all",
		"custom_field":  "keep-me",
	}
	data, _ := json.Marshal(old)
	if err := os.WriteFile(credPath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/oauth/token" || r.Method != http.MethodPost {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "old-refresh" {
			http.Error(w, "bad grant", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":7200,"token_type":"Bearer"}`)
	}))
	defer srv.Close()

	tm := newTokenManager(srv.Client())
	tm.oauthHostFor = func(string) string { return srv.URL }

	tok, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false)
	if err != nil || tok != "new-access" {
		t.Fatalf("token = %q, err = %v", tok, err)
	}
	// Second call must reuse the freshly written file token without another refresh.
	tok2, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false)
	if err != nil || tok2 != "new-access" || calls != 1 {
		t.Fatalf("cached token = %q, err = %v, calls = %d", tok2, err, calls)
	}

	updated, err := readCredential(credPath)
	if err != nil {
		t.Fatal(err)
	}
	if updated.RefreshToken != "new-refresh" || updated.Raw["custom_field"] != "keep-me" || updated.Raw["scope"] != "all" {
		t.Fatalf("written credential lost fields: %+v", updated)
	}
}

func TestTokenManagerFallsBackToConfigAPIKey(t *testing.T) {
	home := t.TempDir()
	cfg := "default_model = \"k3\"\n[providers.\"managed:kimi-code\"]\nbase_url = \"https://api.kimi.com/coding/v1\"\napi_key = \"sk-test-key\"\n[providers.\"managed:kimi-code\".oauth]\nkey = \"kimi-code\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	tm := newTokenManager(nil)
	tok, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false)
	if err != nil || tok != "sk-test-key" {
		t.Fatalf("token = %q, err = %v", tok, err)
	}
}

func TestTokenManagerRecoversFromExternalTokenRotation(t *testing.T) {
	home := t.TempDir()
	credDir := filepath.Join(home, "credentials")
	_ = os.MkdirAll(credDir, 0o700)
	credPath := filepath.Join(credDir, "kimi-code.json")

	oldData, _ := json.Marshal(map[string]any{
		"access_token":  "stale-access",
		"refresh_token": "old-rotated-refresh",
		"expires_at":    time.Now().Add(-time.Minute).Unix(),
	})
	_ = os.WriteFile(credPath, oldData, 0o600)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate Kimi Desktop / CLI refreshing first and rotating the file on disk.
		freshData, _ := json.Marshal(map[string]any{
			"access_token":  "fresh-external-access",
			"refresh_token": "new-external-refresh",
			"expires_at":    time.Now().Add(time.Hour).Unix(),
			"expires_in":    3600,
		})
		_ = os.WriteFile(credPath, freshData, 0o600)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token already used"}`))
	}))
	defer srv.Close()

	tm := newTokenManager(srv.Client())
	tm.oauthHostFor = func(string) string { return srv.URL }

	tok, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false)
	if err != nil || tok != "fresh-external-access" {
		t.Fatalf("expected recovery to fresh external token, got token=%q err=%v", tok, err)
	}
}
