package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"kimi-glance/internal/kimiapi"
	"kimi-glance/modules/androidwidget"
)

type AndroidWidgetConfig struct {
	Region            string `json:"region"`
	Theme             string `json:"theme"`
	RemoteURL         string `json:"remoteUrl"`
	RemoteDeviceID    string `json:"remoteDeviceId"`
	RemoteDeviceAlias string `json:"remoteDeviceAlias"`
	IntervalMinutes   int    `json:"intervalMinutes"`
	ShowSessions      bool   `json:"showSessions"`
	LoggedIn          bool   `json:"loggedIn"`
	AccountName       string `json:"accountName"`
}

type AndroidWidgetInput struct {
	Region          string `json:"region"`
	Theme           string `json:"theme"`
	IntervalMinutes int    `json:"intervalMinutes"`
	ShowSessions    bool   `json:"showSessions"`
	RemoteDeviceID  string `json:"remoteDeviceId"`
}

type publicRemoteDevice struct {
	DeviceID string `json:"deviceId"`
	Alias    string `json:"alias"`
	Platform string `json:"platform"`
	Status   string `json:"status"`
}

type AndroidService struct {
	once        sync.Once
	bridge      androidwidget.Bridge
	initErr     error
	storeMu     sync.Mutex
	loginMu     sync.Mutex
	loginRaw    string
	loginCancel context.CancelFunc
	refreshMu   sync.Mutex
	refreshing  bool
	openMu      sync.Mutex
	opening     bool
}

func (s *AndroidService) nativeBridge() (androidwidget.Bridge, error) {
	s.once.Do(func() {
		s.bridge, s.initErr = androidwidget.NewBridge()
	})
	return s.bridge, s.initErr
}

type nativeTokenStore struct{ s *AndroidService }

func (st nativeTokenStore) LoadTokens() (kimiapi.Credentials, error) {
	b, err := st.s.nativeBridge()
	if err != nil {
		return kimiapi.Credentials{}, err
	}
	raw, err := b.GetConfig()
	if err != nil {
		return kimiapi.Credentials{}, err
	}
	var v struct {
		AccessToken     string `json:"accessToken"`
		RefreshToken    string `json:"refreshToken"`
		AccessExpiresAt int64  `json:"accessExpiresAt"`
		ExpiresIn       int64  `json:"expiresIn"`
	}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return kimiapi.Credentials{}, err
	}
	return kimiapi.Credentials{AccessToken: v.AccessToken, RefreshToken: v.RefreshToken, ExpiresAt: v.AccessExpiresAt, ExpiresIn: v.ExpiresIn}, nil
}

func (st nativeTokenStore) SaveTokens(c kimiapi.Credentials) error {
	st.s.storeMu.Lock()
	defer st.s.storeMu.Unlock()
	b, err := st.s.nativeBridge()
	if err != nil {
		return err
	}
	raw, err := b.GetConfig()
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		m = map[string]any{}
	}
	m["accessToken"] = c.AccessToken
	m["refreshToken"] = c.RefreshToken
	m["accessExpiresAt"] = c.ExpiresAt
	m["expiresIn"] = c.ExpiresIn
	out, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return b.SaveAuthConfig(string(out))
}

type nativeSessionStore struct{ s *AndroidService }

func (st nativeSessionStore) LoadSession() (kimiapi.CookieSession, error) {
	b, err := st.s.nativeBridge()
	if err != nil {
		return kimiapi.CookieSession{}, err
	}
	raw, err := b.LoadSession()
	if err != nil {
		return kimiapi.CookieSession{}, err
	}
	var v struct {
		RawCookies []string `json:"rawCookies"`
		Header     string   `json:"header"`
	}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return kimiapi.CookieSession{}, err
	}
	return kimiapi.CookieSession{RawCookies: v.RawCookies, Header: v.Header}, nil
}

func (st nativeSessionStore) SaveSession(c kimiapi.CookieSession) error {
	b, err := st.s.nativeBridge()
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(c.RawCookies)
	return b.SaveSession(string(raw))
}

func (s *AndroidService) configMap() (map[string]any, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return nil, err
	}
	raw, err := b.GetConfig()
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *AndroidService) saveConfigMap(m map[string]any) error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return b.SaveAuthConfig(string(raw))
}

func (s *AndroidService) coreClient(region string) (*kimiapi.Client, string, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return nil, "", err
	}
	m := map[string]any{}
	if raw, rerr := b.GetConfig(); rerr == nil {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	deviceID, _ := m["deviceId"].(string)
	if deviceID == "" {
		buf := make([]byte, 16)
		_, _ = rand.Read(buf)
		deviceID = hex.EncodeToString(buf)
		m["deviceId"] = deviceID
		_ = s.saveConfigMap(m)
	}
	profile := kimiapi.ProfileForRegion(region)
	httpClient := &http.Client{Timeout: 25 * time.Second}
	return kimiapi.NewClient(profile, nativeTokenStore{s}, nativeSessionStore{s}, deviceID, httpClient), deviceID, nil
}

func regionOf(m map[string]any) string {
	r, _ := m["region"].(string)
	if r != "global" {
		return "mainland-cn"
	}
	return r
}

func publicAndroidConfig(raw string) (AndroidWidgetConfig, error) {
	var cfg struct {
		Region            string `json:"region"`
		Theme             string `json:"theme"`
		RemoteURL         string `json:"remoteUrl"`
		RemoteDeviceID    string `json:"remoteDeviceId"`
		RemoteDeviceAlias string `json:"remoteDeviceAlias"`
		IntervalMinutes   int    `json:"intervalMinutes"`
		ShowSessions      bool   `json:"showSessions"`
		AccessToken       string `json:"accessToken"`
		RefreshToken      string `json:"refreshToken"`
		AccountName       string `json:"accountName"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return AndroidWidgetConfig{}, err
	}
	return AndroidWidgetConfig{
		Region: cfg.Region, Theme: cfg.Theme, RemoteURL: cfg.RemoteURL,
		RemoteDeviceID: cfg.RemoteDeviceID, RemoteDeviceAlias: cfg.RemoteDeviceAlias,
		IntervalMinutes: cfg.IntervalMinutes, ShowSessions: cfg.ShowSessions,
		LoggedIn: cfg.AccessToken != "" || cfg.RefreshToken != "", AccountName: cfg.AccountName,
	}, nil
}

func (s *AndroidService) GetAndroidConfig() (AndroidWidgetConfig, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
	raw, err := b.GetConfig()
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
	return publicAndroidConfig(raw)
}

func (s *AndroidService) SaveAndroidConfig(input AndroidWidgetInput) (AndroidWidgetConfig, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
	if input.Region != "global" {
		input.Region = "mainland-cn"
	}
	switch input.Theme {
	case "dark", "light":
	default:
		input.Theme = "system"
	}
	if input.IntervalMinutes < 15 {
		input.IntervalMinutes = 15
	}
	if input.IntervalMinutes > 1440 {
		input.IntervalMinutes = 1440
	}
	m, err := s.configMap()
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
	if regionOf(m) != input.Region {
		for _, key := range []string{"accessToken", "refreshToken", "accountName", "remoteUrl", "remoteDeviceId", "remoteDeviceAlias"} {
			m[key] = ""
		}
		m["accessExpiresAt"] = 0
		m["remoteDevices"] = []any{}
		_ = b.ClearSession()
	}
	m["region"] = input.Region
	m["theme"] = input.Theme
	m["intervalMinutes"] = input.IntervalMinutes
	m["showSessions"] = input.ShowSessions
	if input.RemoteDeviceID != "" {
		m["remoteDeviceId"] = input.RemoteDeviceID
	}
	next, _ := json.Marshal(m)
	if err := b.SaveConfig(string(next)); err != nil {
		return AndroidWidgetConfig{}, err
	}
	return publicAndroidConfig(string(next))
}

func (s *AndroidService) GetAndroidState() (string, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return "", err
	}
	return b.GetState()
}

func (s *AndroidService) RefreshAndroidNow() error {
	if err := s.nativeBridgeCheck(); err != nil {
		return err
	}
	s.refreshMu.Lock()
	if s.refreshing {
		s.refreshMu.Unlock()
		return nil
	}
	s.refreshing = true
	s.refreshMu.Unlock()
	go s.refreshGoUsage()
	return nil
}

func (s *AndroidService) nativeBridgeCheck() error {
	_, err := s.nativeBridge()
	return err
}

func (s *AndroidService) refreshGoUsage() {
	defer func() {
		s.refreshMu.Lock()
		s.refreshing = false
		s.refreshMu.Unlock()
	}()
	b, err := s.nativeBridge()
	if err != nil {
		return
	}
	m, _ := s.configMap()
	client, _, err := s.coreClient(regionOf(m))
	if err != nil {
		_ = b.PublishError(err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	snap, err := client.FetchUsage(ctx)
	if err != nil {
		_ = b.PublishError(err.Error())
		return
	}
	raw, _ := json.Marshal(snap)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	body["remoteUrl"] = m["remoteUrl"]
	body["sessions"] = map[string]any{}
	out, _ := json.Marshal(body)
	_ = b.PublishState(string(out))
}

func (s *AndroidService) PinAndroidWidget() error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.RequestPin()
}

func (s *AndroidService) setLoginState(raw string) {
	s.loginMu.Lock()
	s.loginRaw = raw
	s.loginMu.Unlock()
}

func jsonLine(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *AndroidService) StartAndroidLogin(region string) error {
	if _, err := s.nativeBridge(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.loginMu.Lock()
	if s.loginCancel != nil {
		s.loginCancel()
	}
	s.loginCancel = cancel
	s.loginRaw = `{"status":"starting","message":"正在请求官方 OAuth 设备码…"}`
	s.loginMu.Unlock()

	go s.runOAuthLogin(ctx, region)
	return nil
}

func (s *AndroidService) runOAuthLogin(ctx context.Context, region string) {
	client, _, err := s.coreClient(region)
	if err != nil {
		s.setLoginState(jsonLine(map[string]string{"status": "error", "message": err.Error()}))
		return
	}
	flow, err := client.StartDeviceLogin(ctx)
	if err != nil {
		s.setLoginState(jsonLine(map[string]string{"status": "error", "message": err.Error()}))
		return
	}
	emitPending := func() string {
		raw, _ := json.Marshal(flow)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["status"] = "pending"
		return jsonLine(m)
	}
	s.setLoginState(emitPending())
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
		if pollErr != nil {
			errCount++
			if errCount < 5 {
				continue
			}
			s.setLoginState(jsonLine(map[string]string{"status": "error", "message": "OAuth 轮询网络异常：" + pollErr.Error()}))
			return
		}
		errCount = 0
		if result.Interval >= 1 {
			flow.Interval = result.Interval
		}
		switch result.Status {
		case "pending":
			s.setLoginState(emitPending())
		case "authenticated":
			accountName, alias, remoteURL, finishErr := s.finishOAuthLogin(ctx, client)
			if finishErr != nil {
				s.setLoginState(jsonLine(map[string]string{"status": "error", "message": finishErr.Error()}))
				return
			}
			s.setLoginState(jsonLine(map[string]any{
				"status": "authenticated", "userCode": flow.UserCode,
				"accountName": accountName, "remoteDeviceAlias": alias, "remoteUrl": remoteURL,
			}))
			go s.refreshGoUsage()
			return
		default:
			msg := result.Message
			if msg == "" {
				msg = result.Status
			}
			s.setLoginState(jsonLine(map[string]string{"status": result.Status, "message": msg}))
			return
		}
	}
}

func (s *AndroidService) finishOAuthLogin(ctx context.Context, client *kimiapi.Client) (string, string, string, error) {
	if _, err := client.ExchangeRemoteSession(ctx); err != nil {
		return "", "", "", err
	}
	accountName := ""
	if account, err := client.AccountInfo(ctx); err == nil {
		accountName = strings.TrimSpace(account.Nickname)
	}
	if err := s.writeRemoteDevices(ctx, client, accountName); err != nil {
		return "", "", "", err
	}
	m, _ := s.configMap()
	b, _ := s.nativeBridge()
	if b != nil {
		_ = b.SchedulePeriodic()
	}
	return accountName, toString(m["remoteDeviceAlias"]), toString(m["remoteUrl"]), nil
}

func toString(v any) string { s, _ := v.(string); return s }

func (s *AndroidService) writeRemoteDevices(ctx context.Context, client *kimiapi.Client, accountName string) error {
	devices, err := client.RemoteDevices(ctx)
	if err != nil {
		return err
	}
	m, err := s.configMap()
	if err != nil {
		return err
	}
	preferred := toString(m["remoteDeviceId"])
	online := make([]publicRemoteDevice, 0, len(devices))
	selectedID, selectedAlias := "", ""
	for _, d := range devices {
		if d.Status != "online" || d.DeviceID == "" {
			continue
		}
		alias := d.Alias
		if alias == "" {
			alias = d.DeviceID[:min(8, len(d.DeviceID))]
		}
		online = append(online, publicRemoteDevice{DeviceID: d.DeviceID, Alias: alias, Platform: d.Platform, Status: "online"})
		if d.DeviceID == preferred {
			selectedID, selectedAlias = d.DeviceID, alias
		}
	}
	if selectedID == "" && len(online) > 0 {
		selectedID, selectedAlias = online[0].DeviceID, online[0].Alias
	}
	origin := client.Profile.RemoteOrigin
	remoteURL := origin + "/?rc=1"
	if selectedID != "" {
		remoteURL = strings.TrimRight(origin, "/") + "/devices/" + url.PathEscape(selectedID) + "/?rc=1&from=kimi_code_cli"
	}
	m["remoteDevices"] = online
	m["remoteDeviceId"] = selectedID
	m["remoteDeviceAlias"] = selectedAlias
	m["remoteUrl"] = remoteURL
	if accountName != "" {
		m["accountName"] = accountName
	}
	if err := s.saveConfigMap(m); err != nil {
		return err
	}
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.UpdateRemoteURL(remoteURL)
}

func (s *AndroidService) GetAndroidLoginState() (string, error) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginRaw == "" {
		return `{"status":"idle"}`, nil
	}
	return s.loginRaw, nil
}

func (s *AndroidService) CancelAndroidLogin() error {
	s.loginMu.Lock()
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
	s.loginRaw = `{"status":"cancelled"}`
	s.loginMu.Unlock()
	return nil
}

func (s *AndroidService) LogoutAndroid() error {
	_ = s.CancelAndroidLogin()
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	m, err := s.configMap()
	if err != nil {
		return err
	}
	for _, key := range []string{"accessToken", "refreshToken", "accountName", "remoteUrl", "remoteDeviceId", "remoteDeviceAlias"} {
		m[key] = ""
	}
	m["accessExpiresAt"] = 0
	m["remoteDevices"] = []any{}
	if err := s.saveConfigMap(m); err != nil {
		return err
	}
	return b.ClearSession()
}

func (s *AndroidService) GetAndroidDevices() (string, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return "", err
	}
	return b.GetDevices()
}

func (s *AndroidService) SelectAndroidDevice(deviceID string) error {
	if deviceID == "" {
		return errors.New("缺少设备 ID")
	}
	m, err := s.configMap()
	if err != nil {
		return err
	}
	region := regionOf(m)
	b, _ := s.nativeBridge()
	rawDevices, err := b.GetDevices()
	if err != nil {
		return err
	}
	var devices []publicRemoteDevice
	if err := json.Unmarshal([]byte(rawDevices), &devices); err != nil {
		return err
	}
	origin := kimiapi.ProfileForRegion(region).RemoteOrigin
	for _, d := range devices {
		if d.DeviceID == deviceID {
			remoteURL := strings.TrimRight(origin, "/") + "/devices/" + url.PathEscape(deviceID) + "/?rc=1&from=kimi_code_cli"
			m["remoteDeviceId"] = deviceID
			m["remoteDeviceAlias"] = d.Alias
			m["remoteUrl"] = remoteURL
			if err := s.saveConfigMap(m); err != nil {
				return err
			}
			return b.UpdateRemoteURL(remoteURL)
		}
	}
	return errors.New("所选设备不在当前在线列表中")
}

func (s *AndroidService) OpenAndroidRemote(_ string) error {
	if _, err := s.nativeBridge(); err != nil {
		return err
	}
	s.openMu.Lock()
	if s.opening {
		s.openMu.Unlock()
		return nil
	}
	s.opening = true
	s.openMu.Unlock()
	go func() {
		defer func() {
			s.openMu.Lock()
			s.opening = false
			s.openMu.Unlock()
		}()
		b, err := s.nativeBridge()
		if err != nil {
			return
		}
		m, _ := s.configMap()
		client, _, err := s.coreClient(regionOf(m))
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		if _, err := client.ExchangeRemoteSession(ctx); err != nil {
			return
		}
		_ = s.writeRemoteDevices(ctx, client, "")
		m, _ = s.configMap()
		_ = b.OpenRemote(toString(m["remoteUrl"]))
	}()
	return nil
}

func (s *AndroidService) OpenAndroidLoginPage(rawURL string) error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.OpenExternal(rawURL)
}
