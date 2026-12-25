package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"kimi-glance/internal/kimiapi"
)

type DesktopLoginState struct {
	Status          string `json:"status"`
	UserCode        string `json:"userCode"`
	VerificationURL string `json:"verificationUrl"`
	Message         string `json:"message"`
	Region          string `json:"region"`
	ExpiresIn       int64  `json:"expiresIn"`
}

type sharedFileTokenStore struct {
	home   string
	region string
}

func (st sharedFileTokenStore) LoadTokens() (kimiapi.Credentials, error) {
	cred, err := readCredential(credentialPath(st.home))
	if err != nil {
		return kimiapi.Credentials{}, err
	}
	return kimiapi.Credentials{
		AccessToken:  cred.AccessToken,
		RefreshToken: cred.RefreshToken,
		ExpiresAt:    cred.ExpiresAt,
		ExpiresIn:    cred.ExpiresIn,
	}, nil
}

func (st sharedFileTokenStore) SaveTokens(c kimiapi.Credentials) error {
	path := credentialPath(st.home)
	raw := map[string]any{}
	if existing, err := readCredentialRetry(path, 2); err == nil && existing.Raw != nil {
		for k, v := range existing.Raw {
			raw[k] = v
		}
	}
	expiresIn := c.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	expiresAt := c.ExpiresAt
	if expiresAt <= 0 {
		expiresAt = time.Now().Unix() + expiresIn
	}
	raw["access_token"] = c.AccessToken
	if c.RefreshToken != "" || raw["refresh_token"] == nil {
		raw["refresh_token"] = c.RefreshToken
	}
	raw["expires_in"] = expiresIn
	raw["expires_at"] = expiresAt
	if c.TokenType != "" {
		raw["token_type"] = c.TokenType
	} else if raw["token_type"] == nil {
		raw["token_type"] = "Bearer"
	}

	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := writeFileAtomic(path, data, 0o600); err != nil {
		return err
	}
	if st.region == "global" || st.region == "mainland-cn" {
		if err := writeFileAtomic(filepath.Join(st.home, "region"), []byte(st.region), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (m *Monitor) desktopLoginHTTPClient() *http.Client {
	if m.client != nil {
		return m.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (m *Monitor) setDesktopLoginStateFor(ctx context.Context, st DesktopLoginState) {
	m.loginMu.Lock()
	if ctx.Err() != nil {
		m.loginMu.Unlock()
		return
	}
	m.loginState = st
	m.loginMu.Unlock()
	m.emitDesktopLoginState(st)
}

func (m *Monitor) emitDesktopLoginState(st DesktopLoginState) {
	m.mu.RLock()
	w := m.win
	sw := m.settingsWin
	m.mu.RUnlock()
	if w != nil {
		_ = DesktopLoginEvent.Emit(w, st)
	}
	if sw != nil && sw != w {
		_ = DesktopLoginEvent.Emit(sw, st)
	}
}

// GetDesktopLoginState returns the current OAuth login flow state.
func (m *Monitor) GetDesktopLoginState() DesktopLoginState {
	m.loginMu.Lock()
	st := m.loginState
	m.loginMu.Unlock()
	if st.Region == "" {
		home := resolveKimiHome(m.getSettings().HomeDir)
		st.Region = detectRegion(home)
	}
	return st
}

// StartDesktopLogin starts the OAuth device authorization flow in the background.
func (m *Monitor) StartDesktopLogin(region string) error {
	home := resolveKimiHome(m.getSettings().HomeDir)
	if region == "" {
		region = detectRegion(home)
	}
	if region != "global" {
		region = "mainland-cn"
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.loginMu.Lock()
	if m.loginCancel != nil {
		m.loginCancel()
	}
	m.loginCancel = cancel
	m.loginState = DesktopLoginState{Status: "starting", Message: "正在请求官方 OAuth 设备码…", Region: region}
	st := m.loginState
	m.loginMu.Unlock()
	m.emitDesktopLoginState(st)

	go m.runDesktopLogin(ctx, region)
	return nil
}

func (m *Monitor) runDesktopLogin(ctx context.Context, region string) {
	rp := profileForRegion(region)
	prof := kimiapi.ProfileForRegion(rp.Region)
	prof.OAuthHost = rp.OAuthHost
	prof.APIBase = rp.BaseURL
	home := resolveKimiHome(m.getSettings().HomeDir)
	store := sharedFileTokenStore{home: home, region: rp.Region}
	client := kimiapi.NewClient(prof, store, nil, "", m.desktopLoginHTTPClient())

	flow, err := client.StartDeviceLogin(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		m.setDesktopLoginStateFor(ctx, DesktopLoginState{Status: "error", Region: region, Message: "请求设备码失败：" + friendlyError(err)})
		return
	}
	baseState := DesktopLoginState{
		Status:          "pending",
		UserCode:        flow.UserCode,
		VerificationURL: flow.VerificationURIComplete,
		Message:         "请在浏览器中确认验证码并完成授权",
		Region:          region,
		ExpiresIn:       flow.ExpiresIn,
	}
	m.setDesktopLoginStateFor(ctx, baseState)
	if ctx.Err() == nil && m.openURL != nil && flow.VerificationURIComplete != "" {
		_ = m.openURL(flow.VerificationURIComplete)
	}

	errCount := 0
	for {
		interval := flow.Interval
		if interval < 1 {
			interval = 5
		}
		timer := time.NewTimer(time.Duration(interval) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		result, pollErr := client.PollDeviceLogin(ctx, flow)
		if ctx.Err() != nil {
			return
		}
		if pollErr != nil {
			errCount++
			if errCount < 5 {
				continue
			}
			m.setDesktopLoginStateFor(ctx, DesktopLoginState{Status: "error", UserCode: flow.UserCode, Region: region, Message: "OAuth 轮询网络异常：" + pollErr.Error()})
			return
		}
		errCount = 0
		if result.Interval >= 1 {
			flow.Interval = result.Interval
		}
		switch result.Status {
		case "pending":
			m.setDesktopLoginStateFor(ctx, baseState)
		case "authenticated":
			m.setDesktopLoginStateFor(ctx, DesktopLoginState{
				Status:   "authenticated",
				UserCode: flow.UserCode,
				Region:   region,
				Message:  "登录成功",
			})
			go m.Refresh()
			return
		default:
			msg := result.Message
			if msg == "" || result.Status == "denied" || result.Status == "expired" {
				switch result.Status {
				case "denied":
					msg = "授权已被拒绝或取消"
				case "expired":
					msg = "设备码已过期，请重新发起登录"
				default:
					msg = result.Status
				}
			}
			m.setDesktopLoginStateFor(ctx, DesktopLoginState{Status: result.Status, UserCode: flow.UserCode, Region: region, Message: msg})
			return
		}
	}
}

// CancelDesktopLogin cancels the in-progress OAuth login flow, if any.
func (m *Monitor) CancelDesktopLogin() error {
	m.loginMu.Lock()
	if m.loginCancel != nil {
		m.loginCancel()
		m.loginCancel = nil
	}
	st := DesktopLoginState{Status: "cancelled", Message: "登录已取消", Region: m.loginState.Region}
	m.loginState = st
	m.loginMu.Unlock()
	return nil
}

// OpenDesktopLoginURL opens an http(s) URL in the system browser.
func (m *Monitor) OpenDesktopLoginURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("无效的授权链接")
	}
	if m.openURL == nil {
		return errors.New("当前环境不支持打开浏览器")
	}
	return m.openURL(rawURL)
}
