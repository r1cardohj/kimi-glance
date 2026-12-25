package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"kimi-glance/internal/kimiapi"
)

type regionProfile struct {
	Region    string
	BaseURL   string
	OAuthHost string
	SiteURL   string
}

func profileForRegion(region string) regionProfile {
	if region == "global" {
		p := regionProfile{
			Region:    "global",
			BaseURL:   "https://api.kimi.ai/coding/v1",
			OAuthHost: "https://auth.kimi.ai",
			SiteURL:   "https://www.kimi.ai",
		}
		applyEnvOverrides(&p)
		return p
	}
	p := regionProfile{
		Region:    "mainland-cn",
		BaseURL:   "https://api.kimi.com/coding/v1",
		OAuthHost: "https://auth.kimi.com",
		SiteURL:   "https://www.kimi.com",
	}
	applyEnvOverrides(&p)
	return p
}

func applyEnvOverrides(p *regionProfile) {
	if v := strings.TrimSpace(os.Getenv("KIMI_CODE_BASE_URL")); v != "" {
		p.BaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("KIMI_CODE_OAUTH_HOST")); v != "" {
		p.OAuthHost = strings.TrimRight(v, "/")
	} else if v := strings.TrimSpace(os.Getenv("KIMI_OAUTH_HOST")); v != "" {
		p.OAuthHost = strings.TrimRight(v, "/")
	}
}

func resolveKimiHome(settingsHome string) string {
	if settingsHome != "" {
		return settingsHome
	}
	if env := os.Getenv("KIMI_CODE_HOME"); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".kimi-code"
	}
	return filepath.Join(home, ".kimi-code")
}

func detectRegion(home string) string {
	data, err := os.ReadFile(filepath.Join(home, "region"))
	if err == nil && strings.TrimSpace(string(data)) == "global" {
		return "global"
	}
	return "mainland-cn"
}

type oauthCredential struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    int64
	ExpiresIn    int64
	Raw          map[string]any
	Path         string
}

type tokenManager struct {
	mu           sync.Mutex
	httpClient   *http.Client
	oauthHostFor func(region string) string
	now          func() time.Time
}

func newTokenManager(client *http.Client) *tokenManager {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &tokenManager{
		httpClient: client,
		oauthHostFor: func(region string) string {
			if v := strings.TrimSpace(os.Getenv("KIMI_CODE_OAUTH_HOST")); v != "" {
				return strings.TrimRight(v, "/")
			}
			return profileForRegion(region).OAuthHost
		},
		now: time.Now,
	}
}

func credentialPath(home string) string {
	primary := filepath.Join(home, "credentials", "kimi-code.json")
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	dir := filepath.Join(home, "credentials")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return primary
	}
	var best string
	var bestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if best == "" || info.ModTime().After(bestTime) {
			best = filepath.Join(dir, e.Name())
			bestTime = info.ModTime()
		}
	}
	if best != "" {
		return best
	}
	return primary
}

// readCredentialRetry tolerates brief atomic-replace gaps or partial writes while
// another client (CLI / Desktop) is writing the shared credential file.
func readCredentialRetry(path string, attempts int) (*oauthCredential, error) {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		cred, err := readCredential(path)
		if err == nil {
			return cred, nil
		}
		lastErr = err
		if i+1 < attempts {
			time.Sleep(120 * time.Millisecond)
		}
	}
	return nil, lastErr
}

func readCredential(path string) (*oauthCredential, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("凭证文件格式无效: %w", err)
	}
	access, _ := raw["access_token"].(string)
	refresh, _ := raw["refresh_token"].(string)
	exp := numberAsInt64(raw["expires_at"])
	if exp > 1e12 {
		exp /= 1000
	}
	return &oauthCredential{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt:    exp,
		ExpiresIn:    numberAsInt64(raw["expires_in"]),
		Raw:          raw,
		Path:         path,
	}, nil
}

func (c *oauthCredential) fresh(now time.Time) bool {
	if c == nil || c.AccessToken == "" {
		return false
	}
	if c.ExpiresAt == 0 {
		return true
	}
	return c.ExpiresAt-now.Unix() > 60
}

type loginRequiredError struct {
	msg string
}

func (e *loginRequiredError) Error() string { return e.msg }

func isLoginRequiredErr(err error) bool {
	if err == nil {
		return false
	}
	var lre *loginRequiredError
	if errors.As(err, &lre) {
		return true
	}
	var se *apiStatusError
	if errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) {
		return true
	}
	return false
}

func isRefreshAuthFailure(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, code := range []string{"(HTTP 400)", "(HTTP 401)", "(HTTP 403)", "invalid_grant"} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func (tm *tokenManager) bearerToken(ctx context.Context, home, region string, settings Settings, forceRefresh bool) (string, error) {
	settingsAPIKey := strings.TrimSpace(settings.APIKey)
	fallbackKey := func() string {
		if settingsAPIKey != "" {
			return settingsAPIKey
		}
		if env := strings.TrimSpace(os.Getenv("KIMI_API_KEY")); env != "" {
			return env
		}
		return readConfigAPIKey(home)
	}

	tm.mu.Lock()
	defer tm.mu.Unlock()

	path := credentialPath(home)
	cred, err := readCredentialRetry(path, 3)
	if err == nil && cred.fresh(tm.now()) && !forceRefresh {
		return cred.AccessToken, nil
	}

	if cred != nil && cred.RefreshToken != "" {
		token, rerr := tm.refreshLocked(ctx, cred, region)
		if rerr == nil {
			return token, nil
		}
		if key := fallbackKey(); key != "" {
			return key, nil
		}
		if isRefreshAuthFailure(rerr) {
			return "", &loginRequiredError{msg: "登录凭证已失效，请重新登录（或在设置中填入 API Key）"}
		}
		return "", rerr
	}

	if key := fallbackKey(); key != "" {
		return key, nil
	}
	if err != nil && errors.Is(err, os.ErrNotExist) {
		return "", &loginRequiredError{msg: "未找到 Kimi 登录凭证，请点击「一键登录」授权，或在设置中填入 API Key"}
	}
	return "", &loginRequiredError{msg: "登录凭证不可用或已过期，请点击「一键登录」重新授权，或在设置中填入 API Key"}
}

func (tm *tokenManager) refreshLocked(ctx context.Context, cred *oauthCredential, region string) (string, error) {
	if latest, err := readCredentialRetry(cred.Path, 3); err == nil && latest.fresh(tm.now()) {
		return latest.AccessToken, nil
	}
	next, err := kimiapi.RefreshTokens(ctx, tm.httpClient, tm.oauthHostFor(region), cred.RefreshToken, nil)
	if err != nil {
		if latest, lerr := readCredentialRetry(cred.Path, 2); lerr == nil && latest.fresh(tm.now()) {
			return latest.AccessToken, nil
		}
		return "", err
	}
	raw := cred.Raw
	if raw == nil {
		raw = map[string]any{}
	}
	raw["access_token"] = next.AccessToken
	raw["refresh_token"] = next.RefreshToken
	raw["expires_in"] = next.ExpiresIn
	raw["expires_at"] = tm.now().Unix() + next.ExpiresIn
	if next.TokenType != "" {
		raw["token_type"] = next.TokenType
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err == nil {
		_ = writeFileAtomic(cred.Path, data, 0o600)
	}
	return next.AccessToken, nil
}

func readConfigAPIKey(home string) string {
	f, err := os.Open(filepath.Join(home, "config.toml"))
	if err != nil {
		return ""
	}
	defer f.Close()
	inProvider := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inProvider = strings.HasPrefix(line, `[providers."managed:kimi-code"]`)
			continue
		}
		if !inProvider || !strings.HasPrefix(line, "api_key") {
			continue
		}
		_, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if unq, err := strconv.Unquote(val); err == nil {
			return strings.TrimSpace(unq)
		}
		val = strings.Trim(val, `"'`)
		return strings.TrimSpace(val)
	}
	return ""
}
