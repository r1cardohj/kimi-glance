package kimiapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const ClientID = "17e5f671-d194-4dfb-9706-5516cb48c098"
const deviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"

type Profile struct {
	Region       string
	OAuthHost    string
	APIBase      string
	RemoteOrigin string
}

func ProfileForRegion(region string) Profile {
	if region == "global" {
		return Profile{Region: "global", OAuthHost: "https://auth.kimi.ai", APIBase: "https://api.kimi.ai/coding/v1", RemoteOrigin: "https://code-rc.kimi.ai"}
	}
	return Profile{Region: "mainland-cn", OAuthHost: "https://auth.kimi.com", APIBase: "https://api.kimi.com/coding/v1", RemoteOrigin: "https://code-rc.kimi.com"}
}

type Credentials struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    int64
	ExpiresIn    int64
	TokenType    string
}

type TokenStore interface {
	LoadTokens() (Credentials, error)
	SaveTokens(Credentials) error
}

type CookieSession struct {
	RawCookies []string
	Header     string
}

type SessionStore interface {
	LoadSession() (CookieSession, error)
	SaveSession(CookieSession) error
}

type DeviceFlow struct {
	DeviceCode              string `json:"-"`
	UserCode                string `json:"userCode"`
	VerificationURI         string `json:"verificationUri"`
	VerificationURIComplete string `json:"verificationUrl"`
	ExpiresIn               int64  `json:"expiresIn"`
	Interval                int    `json:"interval"`
	Region                  string `json:"region"`
}

type PollResult struct {
	Status   string `json:"status"`
	UserCode string `json:"userCode,omitempty"`
	Interval int    `json:"interval,omitempty"`
	Message  string `json:"message,omitempty"`
}

type QuotaWindow struct {
	Present   bool    `json:"present"`
	UsedRatio float64 `json:"usedRatio"`
	Used      int64   `json:"used"`
	Limit     int64   `json:"limit"`
	Remaining int64   `json:"remaining"`
	HasCounts bool    `json:"hasCounts"`
	ResetTime string  `json:"resetTime"`
}

type UsageSnapshot struct {
	Limit5h        QuotaWindow `json:"limit5h"`
	Limit7d        QuotaWindow `json:"limit7d"`
	MonthTotal     QuotaWindow `json:"monthTotal"`
	MonthCode      QuotaWindow `json:"monthCode"`
	MonthKimiRatio float64     `json:"monthKimiRatio"`
	PlanName       string      `json:"planName"`
}

type Account struct {
	UserID        string `json:"user_id"`
	Nickname      string `json:"nickname"`
	UserLevelName string `json:"user_level_name"`
}

type RemoteDevice struct {
	DeviceID           string `json:"device_id"`
	Alias              string `json:"alias"`
	Status             string `json:"status"`
	Platform           string `json:"platform"`
	LastRemoteAccessAt string `json:"last_remote_access_at"`
}

type Client struct {
	Profile  Profile
	HTTP     *http.Client
	Tokens   TokenStore
	Sessions SessionStore
	DeviceID string
	Now      func() time.Time
	mu       sync.Mutex
}

func NewClient(profile Profile, tokens TokenStore, sessions SessionStore, deviceID string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 25 * time.Second}
	}
	return &Client{Profile: profile, HTTP: httpClient, Tokens: tokens, Sessions: sessions, DeviceID: deviceID}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) deviceHeaders() map[string]string {
	headers := map[string]string{
		"X-Msh-Platform": "kimi_code_cli",
		"X-Msh-Version":  "kimi-code/0.40.1",
		"Accept":         "application/json",
	}
	if c.DeviceID != "" {
		headers["X-Msh-Device-Id"] = c.DeviceID
	}
	return headers
}

func (c *Client) do(ctx context.Context, method, rawURL string, body []byte, contentType string, headers map[string]string) (int, []byte, http.Header, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	for key, value := range headers {
		if value != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, data, resp.Header, err
}

func formBytes(values url.Values) []byte { return []byte(values.Encode()) }

func errorDetail(body []byte, fallback string) string {
	var m map[string]any
	if json.Unmarshal(body, &m) == nil {
		for _, key := range []string{"error_description", "message"} {
			if s, ok := m[key].(string); ok && s != "" {
				return s
			}
		}
		switch e := m["error"].(type) {
		case string:
			if e != "" {
				return e
			}
		case map[string]any:
			if s, ok := e["message"].(string); ok && s != "" {
				return s
			}
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 120 {
		s = s[:120]
	}
	if s == "" {
		return fallback
	}
	return s
}

func RefreshTokens(ctx context.Context, httpClient *http.Client, oauthHost, refreshToken string, headers map[string]string) (Credentials, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	form := url.Values{"client_id": {ClientID}, "grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(oauthHost, "/")+"/api/oauth/token", bytes.NewReader(formBytes(form)))
	if err != nil {
		return Credentials{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Credentials{}, fmt.Errorf("刷新登录凭证失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Credentials{}, err
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	if resp.StatusCode != http.StatusOK {
		return Credentials{}, fmt.Errorf("刷新登录凭证失败 (HTTP %d): %s", resp.StatusCode, errorDetail(body, "refresh failed"))
	}
	access, _ := m["access_token"].(string)
	if access == "" {
		return Credentials{}, errors.New("刷新登录凭证响应缺少 access_token")
	}
	refresh, _ := m["refresh_token"].(string)
	if refresh == "" {
		refresh = refreshToken
	}
	expiresIn := asInt64(m["expires_in"])
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	tokenType, _ := m["token_type"].(string)
	return Credentials{AccessToken: access, RefreshToken: refresh, ExpiresIn: expiresIn, TokenType: tokenType}, nil
}

func (c *Client) StartDeviceLogin(ctx context.Context) (DeviceFlow, error) {
	status, body, _, err := c.do(ctx, http.MethodPost, strings.TrimRight(c.Profile.OAuthHost, "/")+"/api/oauth/device_authorization",
		formBytes(url.Values{"client_id": {ClientID}}), "application/x-www-form-urlencoded", c.deviceHeaders())
	if err != nil {
		return DeviceFlow{}, err
	}
	if status != http.StatusOK {
		return DeviceFlow{}, fmt.Errorf("OAuth 设备授权请求失败 (HTTP %d): %s", status, errorDetail(body, "device authorization failed"))
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return DeviceFlow{}, err
	}
	deviceCode, _ := m["device_code"].(string)
	userCode, _ := m["user_code"].(string)
	baseURI, _ := m["verification_uri"].(string)
	completeURI, _ := m["verification_uri_complete"].(string)
	if completeURI == "" {
		completeURI = baseURI
	}
	if deviceCode == "" || userCode == "" || !validHTTPURL(completeURI) {
		return DeviceFlow{}, errors.New("OAuth 设备授权响应字段不完整")
	}
	interval := int(asInt64(m["interval"]))
	if interval < 2 {
		interval = 2
	}
	if interval > 30 {
		interval = 30
	}
	expiresIn := asInt64(m["expires_in"])
	if expiresIn <= 0 {
		expiresIn = 900
	}
	return DeviceFlow{DeviceCode: deviceCode, UserCode: userCode, VerificationURI: baseURI, VerificationURIComplete: completeURI,
		ExpiresIn: expiresIn, Interval: interval, Region: c.Profile.Region}, nil
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func (c *Client) PollDeviceLogin(ctx context.Context, flow DeviceFlow) (PollResult, error) {
	status, body, _, err := c.do(ctx, http.MethodPost, strings.TrimRight(c.Profile.OAuthHost, "/")+"/api/oauth/token",
		formBytes(url.Values{"client_id": {ClientID}, "device_code": {flow.DeviceCode}, "grant_type": {deviceGrantType}}),
		"application/x-www-form-urlencoded", c.deviceHeaders())
	if err != nil {
		return PollResult{}, err
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	if status == http.StatusOK {
		access, _ := m["access_token"].(string)
		if access != "" {
			refresh, _ := m["refresh_token"].(string)
			expiresIn := asInt64(m["expires_in"])
			if expiresIn <= 0 {
				expiresIn = 900
			}
			creds := Credentials{AccessToken: access, RefreshToken: refresh, ExpiresAt: c.now().Unix() + expiresIn, ExpiresIn: expiresIn}
			if c.Tokens != nil {
				if err := c.Tokens.SaveTokens(creds); err != nil {
					return PollResult{}, err
				}
			}
			return PollResult{Status: "authenticated", UserCode: flow.UserCode}, nil
		}
	}
	code, _ := m["error"].(string)
	interval := flow.Interval
	switch code {
	case "authorization_pending":
		return PollResult{Status: "pending", UserCode: flow.UserCode, Interval: interval}, nil
	case "slow_down":
		interval += 5
		return PollResult{Status: "pending", UserCode: flow.UserCode, Interval: interval}, nil
	case "access_denied":
		return PollResult{Status: "denied", UserCode: flow.UserCode}, nil
	case "expired_token":
		return PollResult{Status: "expired", UserCode: flow.UserCode}, nil
	}
	return PollResult{Status: "error", UserCode: flow.UserCode, Message: errorDetail(body, fmt.Sprintf("OAuth 授权失败 (HTTP %d)", status))}, nil
}

func (c *Client) AccessToken(ctx context.Context, forceRefresh bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Tokens == nil {
		return "", errors.New("TokenStore 未配置")
	}
	creds, err := c.Tokens.LoadTokens()
	if err != nil {
		return "", err
	}
	now := c.now().Unix()
	if !forceRefresh && creds.AccessToken != "" && (creds.ExpiresAt == 0 || creds.ExpiresAt-now > 60) {
		return creds.AccessToken, nil
	}
	if creds.RefreshToken == "" {
		return "", errors.New("请先使用 OAuth 登录 Kimi Code")
	}
	next, err := RefreshTokens(ctx, c.HTTP, c.Profile.OAuthHost, creds.RefreshToken, nil)
	if err != nil {
		return "", err
	}
	creds.AccessToken = next.AccessToken
	creds.RefreshToken = next.RefreshToken
	creds.ExpiresIn = next.ExpiresIn
	creds.ExpiresAt = c.now().Unix() + next.ExpiresIn
	if err := c.Tokens.SaveTokens(creds); err != nil {
		return "", err
	}
	return creds.AccessToken, nil
}

func (c *Client) usageGet(ctx context.Context, path string, retry bool) ([]byte, error) {
	token, err := c.AccessToken(ctx, false)
	if err != nil {
		return nil, err
	}
	status, body, _, err := c.do(ctx, http.MethodGet, strings.TrimRight(c.Profile.APIBase, "/")+path, nil, "", map[string]string{"Authorization": "Bearer " + token})
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized && retry {
		token, err = c.AccessToken(ctx, true)
		if err != nil {
			return nil, err
		}
		status, body, _, err = c.do(ctx, http.MethodGet, strings.TrimRight(c.Profile.APIBase, "/")+path, nil, "", map[string]string{"Authorization": "Bearer " + token})
		if err != nil {
			return nil, err
		}
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("额度接口请求失败 (HTTP %d): %s", status, errorDetail(body, "request failed"))
	}
	return body, nil
}

func (c *Client) FetchUsage(ctx context.Context) (UsageSnapshot, error) {
	body, err := c.usageGet(ctx, "/usages", true)
	if err != nil {
		return UsageSnapshot{}, err
	}
	snap, err := parseUsage(body)
	if err != nil {
		return UsageSnapshot{}, err
	}
	if profileBody, perr := c.usageGet(ctx, "/me", true); perr == nil {
		var m map[string]any
		if json.Unmarshal(profileBody, &m) == nil {
			if name, ok := m["user_level_name"].(string); ok && strings.TrimSpace(name) != "" {
				snap.PlanName = strings.TrimSpace(name)
			}
		}
	}
	if snap.PlanName == "" {
		snap.PlanName = "Kimi Code"
	}
	return snap, nil
}

func (c *Client) ExchangeRemoteSession(ctx context.Context) (CookieSession, error) {
	if _, err := c.AccessToken(ctx, false); err != nil {
		return CookieSession{}, err
	}
	creds, err := c.Tokens.LoadTokens()
	if err != nil {
		return CookieSession{}, err
	}
	if creds.RefreshToken == "" {
		return CookieSession{}, errors.New("缺少 Refresh Token，请重新 OAuth 登录")
	}
	expiresIn := creds.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 900
	}
	payload, _ := json.Marshal(map[string]any{"access_token": creds.AccessToken, "refresh_token": creds.RefreshToken, "expires_in": expiresIn})
	status, body, headers, err := c.do(ctx, http.MethodPost, strings.TrimRight(c.Profile.RemoteOrigin, "/")+"/auth/exchange", payload, "application/json", nil)
	if err != nil {
		return CookieSession{}, err
	}
	if status != http.StatusNoContent {
		return CookieSession{}, fmt.Errorf("官方网页会话交换失败 (HTTP %d): %s", status, errorDetail(body, "exchange failed"))
	}
	raw := append([]string(nil), headers.Values("Set-Cookie")...)
	session := CookieSession{RawCookies: raw, Header: cookieHeader(raw)}
	if len(raw) == 0 {
		return CookieSession{}, errors.New("网页会话交换未返回 Cookie")
	}
	if c.Sessions != nil {
		if err := c.Sessions.SaveSession(session); err != nil {
			return CookieSession{}, err
		}
	}
	return session, nil
}

func cookieHeader(raw []string) string {
	parts := make([]string, 0, len(raw))
	for _, line := range raw {
		pair := strings.TrimSpace(strings.SplitN(line, ";", 2)[0])
		if pair != "" {
			parts = append(parts, pair)
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) session(ctx context.Context, forceExchange bool) (CookieSession, error) {
	if c.Sessions == nil {
		return CookieSession{}, errors.New("SessionStore 未配置")
	}
	if !forceExchange {
		s, err := c.Sessions.LoadSession()
		if err == nil && s.Header != "" {
			return s, nil
		}
	}
	return c.ExchangeRemoteSession(ctx)
}

func (c *Client) sessionGet(ctx context.Context, path string, retry bool) ([]byte, error) {
	s, err := c.session(ctx, false)
	if err != nil {
		return nil, err
	}
	status, body, _, err := c.do(ctx, http.MethodGet, strings.TrimRight(c.Profile.RemoteOrigin, "/")+path, nil, "", map[string]string{"Cookie": s.Header})
	if err != nil {
		return nil, err
	}
	if (status == http.StatusUnauthorized || status == http.StatusForbidden) && retry {
		if _, err := c.ExchangeRemoteSession(ctx); err != nil {
			return nil, err
		}
		return c.sessionGet(ctx, path, false)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("远程会话接口请求失败 (HTTP %d): %s", status, errorDetail(body, "request failed"))
	}
	return body, nil
}

func (c *Client) AccountInfo(ctx context.Context) (Account, error) {
	body, err := c.sessionGet(ctx, "/auth/me", true)
	if err != nil {
		return Account{}, err
	}
	var out Account
	if err := json.Unmarshal(body, &out); err != nil {
		return Account{}, err
	}
	return out, nil
}

func (c *Client) RemoteDevices(ctx context.Context) ([]RemoteDevice, error) {
	body, err := c.sessionGet(ctx, "/v1/remote/devices", true)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Devices []RemoteDevice `json:"devices"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	return payload.Devices, nil
}

func parseUsage(body []byte) (UsageSnapshot, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return UsageSnapshot{}, err
	}
	var out UsageSnapshot
	usages, _ := payload["usages"].(map[string]any)
	out.Limit5h = parseQuotaEntry(quotaMap(usages, "limit_5h"))
	out.Limit7d = parseQuotaEntry(quotaMap(usages, "limit_7d"))
	out.MonthTotal = parseQuotaEntry(quotaMap(usages, "limit_month_total"))
	out.MonthCode = parseQuotaEntry(quotaMap(usages, "limit_month_code"))
	limits, _ := payload["limits"].([]any)
	fiveLimit := parseLimitsWindow(limits, 5*3600)
	if fiveLimit.Present && (!out.Limit5h.Present || fiveLimit.HasCounts) {
		out.Limit5h = fiveLimit
	}
	sevenLimit := parseLimitsWindow(limits, 7*86400)
	if sevenLimit.Present && !out.Limit7d.Present {
		out.Limit7d = sevenLimit
	}
	if out.MonthTotal.Present {
		out.MonthKimiRatio = math.Max(0, out.MonthTotal.UsedRatio-out.MonthCode.UsedRatio)
	}
	if !out.Limit5h.Present && !out.MonthTotal.Present && !out.Limit7d.Present {
		return UsageSnapshot{}, errors.New("接口响应中没有可用的额度窗口数据")
	}
	return out, nil
}

func quotaMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	out, _ := m[key].(map[string]any)
	return out
}

func parseQuotaEntry(m map[string]any) QuotaWindow {
	if m == nil {
		return QuotaWindow{}
	}
	ratio, ok := asFloat(m["used_ratio"])
	if !ok {
		return QuotaWindow{}
	}
	ratio = math.Max(0, math.Min(1, ratio))
	reset, _ := m["reset_time"].(string)
	if reset == "" {
		reset, _ = m["resetTime"].(string)
	}
	return QuotaWindow{Present: true, UsedRatio: ratio, ResetTime: reset}
}

func parseLimitsWindow(items []any, target int64) QuotaWindow {
	best := QuotaWindow{}
	bestDiff := int64(math.MaxInt64)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		window, _ := item["window"].(map[string]any)
		secs := windowSeconds(window)
		diff := secs - target
		if diff < 0 {
			diff = -diff
		}
		if secs == 0 || diff > target/10 || diff >= bestDiff {
			continue
		}
		detail, _ := item["detail"].(map[string]any)
		if detail == nil {
			continue
		}
		limit := asInt64(detail["limit"])
		used := asInt64(detail["used"])
		remaining := asInt64(detail["remaining"])
		var ratio float64
		if limit > 0 {
			if _, ok := asFloat(detail["used"]); !ok && limit > remaining {
				used = limit - remaining
			}
			ratio = float64(used) / float64(limit)
		} else if v, ok := asFloat(detail["used_ratio"]); ok {
			ratio = v
		} else {
			continue
		}
		reset, _ := detail["resetTime"].(string)
		if reset == "" {
			reset, _ = detail["reset_time"].(string)
		}
		best = QuotaWindow{Present: true, UsedRatio: math.Max(0, math.Min(1, ratio)), Used: used, Limit: limit, Remaining: remaining, HasCounts: limit > 0, ResetTime: reset}
		bestDiff = diff
	}
	return best
}

func windowSeconds(w map[string]any) int64 {
	d := asInt64(w["duration"])
	switch strings.ToUpper(stringValue(w["timeUnit"])) {
	case "TIME_UNIT_MINUTE", "MINUTE", "MINUTES":
		return d * 60
	case "TIME_UNIT_HOUR", "HOUR", "HOURS":
		return d * 3600
	case "TIME_UNIT_SECOND", "SECOND", "SECONDS":
		return d
	case "TIME_UNIT_DAY", "DAY", "DAYS":
		return d * 86400
	default:
		if d <= 1000 {
			return d * 60
		}
		return d
	}
}

func stringValue(v any) string { s, _ := v.(string); return s }

func asInt64(v any) int64 { f, _ := asFloat(v); return int64(math.Trunc(f)) }

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		var n json.Number = json.Number(strings.TrimSpace(x))
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
