package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"kimi-glance/internal/kimiapi"
)

func TestSharedFileTokenStoreCreatesCredentialWithoutCLI(t *testing.T) {
	home := filepath.Join(t.TempDir(), "no-cli-home")
	store := sharedFileTokenStore{home: home, region: "global"}

	if err := store.SaveTokens(kimiapi.Credentials{AccessToken: "at-1", RefreshToken: "rt-1", ExpiresIn: 3600}); err != nil {
		t.Fatal(err)
	}
	credPath := filepath.Join(home, "credentials", "kimi-code.json")
	cred, err := readCredential(credPath)
	if err != nil {
		t.Fatalf("expected credential file to be created: %v", err)
	}
	if cred.AccessToken != "at-1" || cred.RefreshToken != "rt-1" || cred.Raw["token_type"] != "Bearer" {
		t.Fatalf("unexpected credential: %+v", cred)
	}
	if runtime.GOOS != "windows" {
		if info, statErr := os.Stat(credPath); statErr == nil && info.Mode().Perm() != 0o600 {
			t.Fatalf("credential perm = %o, want 600", info.Mode().Perm())
		}
	}
	regionData, err := os.ReadFile(filepath.Join(home, "region"))
	if err != nil || string(regionData) != "global" {
		t.Fatalf("region file = %q, err = %v", regionData, err)
	}

	// Existing extra fields and missing rotated refresh token must be preserved.
	data, _ := json.Marshal(map[string]any{
		"access_token": "old", "refresh_token": "old-rt", "expires_at": 1, "custom": "keep",
	})
	_ = os.WriteFile(credPath, data, 0o600)
	if err := store.SaveTokens(kimiapi.Credentials{AccessToken: "at-2", ExpiresIn: 1800}); err != nil {
		t.Fatal(err)
	}
	updated, _ := readCredential(credPath)
	if updated.RefreshToken != "old-rt" || updated.Raw["custom"] != "keep" {
		t.Fatalf("expected preserved fields, got %+v", updated)
	}

	tm := newTokenManager(&http.Client{Timeout: time.Second})
	tok, err := tm.bearerToken(context.Background(), home, "global", Settings{}, false)
	if err != nil || tok != "at-2" {
		t.Fatalf("bearerToken = %q, err = %v", tok, err)
	}
}

func TestDesktopLoginFlowEndToEndWithoutCLI(t *testing.T) {
	home := filepath.Join(t.TempDir(), "fresh-home")
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/oauth/device_authorization":
			fmt.Fprint(w, `{"device_code":"dev-secret","user_code":"WXYZ-1234","verification_uri":"https://www.kimi.com/code/authorize_device","verification_uri_complete":"https://www.kimi.com/code/authorize_device?user_code=WXYZ-1234","expires_in":900,"interval":2}`)
		case "/api/oauth/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"unsupported_grant_type"}`)
				return
			}
			polls++
			if polls == 1 {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"authorization_pending"}`)
				return
			}
			fmt.Fprint(w, `{"access_token":"login-access","refresh_token":"login-refresh","expires_in":3600}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("KIMI_CODE_OAUTH_HOST", srv.URL)

	m := NewMonitor(t.TempDir(), nil)
	m.mu.Lock()
	m.settings.HomeDir = home
	m.mu.Unlock()

	var openMu sync.Mutex
	var opened []string
	m.openURL = func(u string) error {
		openMu.Lock()
		opened = append(opened, u)
		openMu.Unlock()
		return nil
	}

	if err := m.StartDesktopLogin("mainland-cn"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st := m.GetDesktopLoginState()
		switch st.Status {
		case "authenticated":
			goto done
		case "error", "denied", "expired":
			t.Fatalf("login failed: %+v", st)
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("login did not complete in time, last state = %+v", m.GetDesktopLoginState())

done:
	openMu.Lock()
	openedCount := len(opened)
	openMu.Unlock()
	if openedCount != 1 || opened[0] != "https://www.kimi.com/code/authorize_device?user_code=WXYZ-1234" {
		t.Fatalf("auto-open URLs = %v", opened)
	}
	cred, err := readCredential(filepath.Join(home, "credentials", "kimi-code.json"))
	if err != nil || cred.AccessToken != "login-access" || cred.RefreshToken != "login-refresh" {
		t.Fatalf("shared credential after login = %+v, err = %v", cred, err)
	}
	tok, err := m.tokens.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false)
	if err != nil || tok != "login-access" {
		t.Fatalf("bearerToken after login = %q, err = %v", tok, err)
	}
}

func TestOpenDesktopLoginURLValidation(t *testing.T) {
	m := &Monitor{}
	opened := ""
	m.openURL = func(u string) error { opened = u; return nil }
	if err := m.OpenDesktopLoginURL("javascript:alert(1)"); err == nil {
		t.Fatal("expected javascript: URL to be rejected")
	}
	if err := m.OpenDesktopLoginURL("https://auth.kimi.com/authorize"); err != nil || opened != "https://auth.kimi.com/authorize" {
		t.Fatalf("expected valid https URL to open, err = %v", err)
	}
}

func TestAuthErrorsMarkLoginRequired(t *testing.T) {
	home := t.TempDir()
	tm := newTokenManager(&http.Client{Timeout: 2 * time.Second})
	if _, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false); !isLoginRequiredErr(err) {
		t.Fatalf("missing credential should require login, got %v", err)
	}

	credDir := filepath.Join(home, "credentials")
	_ = os.MkdirAll(credDir, 0o700)
	credPath := filepath.Join(credDir, "kimi-code.json")
	expired, _ := json.Marshal(map[string]any{
		"access_token": "stale", "refresh_token": "bad-refresh", "expires_at": time.Now().Add(-time.Minute).Unix(),
	})
	_ = os.WriteFile(credPath, expired, 0o600)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"invalid_grant","error_description":"token revoked"}`)
	}))
	defer srv.Close()
	tm.httpClient = srv.Client()
	tm.oauthHostFor = func(string) string { return srv.URL }

	if _, err := tm.bearerToken(context.Background(), home, "mainland-cn", Settings{}, false); !isLoginRequiredErr(err) {
		t.Fatalf("revoked refresh token should require login, got %v", err)
	}
}
