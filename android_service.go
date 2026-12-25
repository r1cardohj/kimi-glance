package main

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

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

type AndroidService struct {
	once      sync.Once
	bridge    androidwidget.Bridge
	initErr   error
	loginMu   sync.Mutex
	loginRaw  string
	loginStop chan struct{}
	loginSeq  int
}

func (s *AndroidService) nativeBridge() (androidwidget.Bridge, error) {
	s.once.Do(func() {
		s.bridge, s.initErr = androidwidget.NewBridge()
	})
	return s.bridge, s.initErr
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
	raw, err := b.GetConfig()
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
	var current map[string]any
	if err := json.Unmarshal([]byte(raw), &current); err != nil {
		current = map[string]any{}
	}
	if current["region"] != input.Region {
		for _, key := range []string{"accessToken", "refreshToken", "accountName", "remoteUrl", "remoteDeviceId", "remoteDeviceAlias"} {
			current[key] = ""
		}
		current["accessExpiresAt"] = 0
		current["remoteDevices"] = []any{}
	}
	current["region"] = input.Region
	current["theme"] = input.Theme
	current["intervalMinutes"] = input.IntervalMinutes
	current["showSessions"] = input.ShowSessions
	if input.RemoteDeviceID != "" {
		current["remoteDeviceId"] = input.RemoteDeviceID
	}
	next, err := json.Marshal(current)
	if err != nil {
		return AndroidWidgetConfig{}, err
	}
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
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.RefreshNow()
}

func (s *AndroidService) PinAndroidWidget() error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.RequestPin()
}

func (s *AndroidService) OpenAndroidRemote(rawURL string) error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.OpenRemote(rawURL)
}

func (s *AndroidService) setLoginState(raw string) {
	s.loginMu.Lock()
	s.loginRaw = raw
	s.loginMu.Unlock()
}

func (s *AndroidService) StartAndroidLogin(region string) error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	s.loginMu.Lock()
	if s.loginStop != nil {
		close(s.loginStop)
	}
	stop := make(chan struct{})
	s.loginStop = stop
	s.loginSeq++
	seq := s.loginSeq
	s.loginRaw = `{"status":"starting","message":"正在请求官方 OAuth 设备码…"}`
	s.loginMu.Unlock()

	setFor := func(raw string) {
		s.loginMu.Lock()
		if s.loginSeq == seq {
			s.loginRaw = raw
		}
		s.loginMu.Unlock()
	}

	go func() {
		raw, err := b.StartLogin(region)
		if err != nil {
			payload, _ := json.Marshal(map[string]string{"status": "error", "message": err.Error()})
			setFor(string(payload))
			return
		}
		setFor(raw)
		var flow struct {
			Interval int `json:"interval"`
		}
		_ = json.Unmarshal([]byte(raw), &flow)
		if flow.Interval < 1 {
			flow.Interval = 5
		}
		errCount := 0
		for {
			timer := time.NewTimer(time.Duration(flow.Interval) * time.Second)
			select {
			case <-stop:
				timer.Stop()
				setFor(`{"status":"cancelled"}`)
				return
			case <-timer.C:
			}
			poll, pollErr := b.PollLogin()
			if pollErr != nil {
				errCount++
				if errCount >= 5 {
					payload, _ := json.Marshal(map[string]string{"status": "error", "message": "OAuth 轮询网络异常：" + pollErr.Error()})
					setFor(string(payload))
					return
				}
				continue
			}
			errCount = 0
			setFor(poll)
			var result struct {
				Status   string `json:"status"`
				Interval int    `json:"interval"`
			}
			_ = json.Unmarshal([]byte(poll), &result)
			if result.Interval >= 1 {
				flow.Interval = result.Interval
			}
			switch result.Status {
			case "pending":
				continue
			default:
				return
			}
		}
	}()
	return nil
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
	if s.loginStop != nil {
		close(s.loginStop)
		s.loginStop = nil
	}
	s.loginRaw = `{"status":"cancelled"}`
	s.loginSeq++
	s.loginMu.Unlock()
	b, err := s.nativeBridge()
	if err != nil {
		return nil
	}
	return b.CancelLogin()
}

func (s *AndroidService) LogoutAndroid() error {
	s.loginMu.Lock()
	if s.loginStop != nil {
		close(s.loginStop)
		s.loginStop = nil
	}
	s.loginRaw = `{"status":"idle"}`
	s.loginMu.Unlock()
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.Logout()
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
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.SelectDevice(deviceID)
}

func (s *AndroidService) OpenAndroidLoginPage(rawURL string) error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	return b.OpenExternal(rawURL)
}
