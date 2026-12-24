package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type RemoteControlStatus struct {
	Available          bool   `json:"available"` // local HTTP API can control tunnel
	Enabled            bool   `json:"enabled"`
	State              string `json:"state"` // off | starting | on | stopping | unavailable
	URL                string `json:"url"`
	DeviceID           string `json:"deviceId"`
	DeviceName         string `json:"deviceName"`
	Error              string `json:"error"`
	ConflictPID        int    `json:"conflictPid"`
	ConflictOrigin     string `json:"conflictOrigin"`
	OwnerPID           int    `json:"ownerPid"` // external holder pid from lock file (read-only fallback)
	DeviceCount        int    `json:"deviceCount"`
	MaxDevices         int    `json:"maxDevices"`
	LastRemoteAccessAt string `json:"lastRemoteAccessAt"`
	Source             string `json:"source"` // local-api | lock-file | none
	FetchedAt          string `json:"fetchedAt"`
}

type RemoteControlClient struct {
	client     *http.Client
	baseMu     sync.Mutex
	cachedBase string
}

func NewRemoteControlClient() *RemoteControlClient {
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 1500 * time.Millisecond}).DialContext,
		MaxIdleConns:        4,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 3 * time.Second,
	}
	return &RemoteControlClient{client: &http.Client{Transport: tr}}
}

func (c *RemoteControlClient) readToken(home string) string {
	b, _ := os.ReadFile(filepath.Join(home, "server.token"))
	return strings.TrimSpace(string(b))
}

func (c *RemoteControlClient) resolveBase(home string, token string) string {
	c.baseMu.Lock()
	defer c.baseMu.Unlock()
	if c.cachedBase != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		ok := c.getStatusData(ctx, c.cachedBase, token) != nil
		cancel()
		if ok {
			return c.cachedBase
		}
		c.cachedBase = ""
	}
	base := findLiveLocalServer(home, c.client)
	if base == "" {
		// Try rc.json local_origin (e.g. standalone `kimi rc` local server not in instances/)
		if data, err := os.ReadFile(filepath.Join(home, "server", "rc.json")); err == nil {
			var rc struct {
				LocalOrigin string `json:"local_origin"`
			}
			if json.Unmarshal(data, &rc) == nil && strings.HasPrefix(rc.LocalOrigin, "http://") {
				ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
				if c.getStatusData(ctx, rc.LocalOrigin, token) != nil {
					base = strings.TrimRight(rc.LocalOrigin, "/")
				}
				cancel()
			}
		}
	}
	c.cachedBase = base
	return base
}

func (c *RemoteControlClient) invalidateBase() {
	c.baseMu.Lock()
	c.cachedBase = ""
	c.baseMu.Unlock()
}

func (c *RemoteControlClient) getStatusData(ctx context.Context, base, token string) map[string]any {
	body, err := rcHTTP(ctx, c.client, http.MethodGet, base+"/api/v1/remote-control", token, nil)
	if err != nil {
		return nil
	}
	var env struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || (env.Code != 0 && env.Data == nil) {
		return nil
	}
	return env.Data
}

func rcHTTP(ctx context.Context, client *http.Client, method, url, token string, payload any) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	// Parse JSON envelope; app errors may arrive as HTTP non-2xx OR HTTP 200 with non-zero `code`.
	var env struct {
		Code    int             `json:"code"`
		Msg     string          `json:"msg"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
		Details json.RawMessage `json:"details"`
		Error   json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(data, &env)

	isEnvelope := len(data) > 0 && data[0] == '{' && (env.Code != 0 || env.Data != nil || env.Msg != "")
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if env.Code != 0 {
			return nil, &rcAPIError{Message: pickErrText(env.Msg, env.Message, data), Details: firstNonNil(env.Data, env.Details), Code: env.Code}
		}
		return data, nil
	}
	if isEnvelope || env.Code != 0 {
		msg := pickErrText(env.Msg, env.Message, data)
		return nil, &rcAPIError{Message: msg, Details: firstNonNil(env.Details, env.Data), Code: env.Code}
	}
	return nil, fmt.Errorf("远程控制接口 HTTP %d", resp.StatusCode)
}

type rcAPIError struct {
	Message string
	Details json.RawMessage
	Code    int
}

func (e *rcAPIError) Error() string { return e.Message }

func firstNonNil(a, b json.RawMessage) json.RawMessage {
	if len(a) > 0 && string(a) != "null" {
		return a
	}
	return b
}

func pickErrText(msg, message string, raw []byte) string {
	if msg != "" {
		return msg
	}
	if message != "" {
		return message
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		if em, ok := m["error"].(map[string]any); ok {
			if s, ok := em["message"].(string); ok && s != "" {
				return s
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if len([]rune(s)) > 120 {
		s = string([]rune(s)[:120]) + "…"
	}
	return s
}

func mapString(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func mapInt(m map[string]any, k string) int {
	if m == nil {
		return 0
	}
	return int(numberAsInt64(m[k]))
}

func (c *RemoteControlClient) parseStatusData(data map[string]any) RemoteControlStatus {
	st := RemoteControlStatus{
		Available:  true,
		Source:     "local-api",
		Enabled:    false,
		State:      "off",
		URL:        mapString(data, "url"),
		DeviceID:   mapString(data, "device_id"),
		DeviceName: mapString(data, "device_name"),
		Error:      mapString(data, "error"),
		FetchedAt:  time.Now().Format(time.RFC3339),
	}
	if b, ok := data["enabled"].(bool); ok {
		st.Enabled = b
	}
	if s := mapString(data, "state"); s != "" {
		st.State = s
	}
	if cm, ok := data["conflict"].(map[string]any); ok {
		st.ConflictPID = mapInt(cm, "pid")
		st.ConflictOrigin = mapString(cm, "local_origin")
	}
	return st
}

func (c *RemoteControlClient) enrichDevices(home string, token, base string, st *RemoteControlStatus) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	body, err := rcHTTP(ctx, c.client, http.MethodGet, base+"/api/v1/remote-control/devices", token, nil)
	if err != nil {
		return
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Devices []map[string]any `json:"devices"`
			Max     int              `json:"max_devices"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || env.Code != 0 {
		return
	}
	st.DeviceCount = len(env.Data.Devices)
	st.MaxDevices = env.Data.Max
	latest := ""
	for _, d := range env.Data.Devices {
		t := mapString(d, "last_remote_access_at")
		if t == "" {
			continue
		}
		if t > latest {
			latest = t
		}
	}
	st.LastRemoteAccessAt = latest
}

func (c *RemoteControlClient) fallbackFromLock(home string) RemoteControlStatus {
	st := RemoteControlStatus{
		Available: false,
		State:     "unavailable",
		Source:    "none",
		FetchedAt: time.Now().Format(time.RFC3339),
	}
	data, err := os.ReadFile(filepath.Join(home, "server", "rc.json"))
	if err != nil {
		return st
	}
	var lk struct {
		Pid         int    `json:"pid"`
		LocalOrigin string `json:"local_origin"`
		DeviceID    string `json:"device_id"`
		URL         string `json:"url"`
	}
	if json.Unmarshal(data, &lk) != nil || lk.Pid <= 0 || !processAlive(lk.Pid) {
		return st
	}
	// External process holds remote tunnel; read-only display.
	st.Source = "lock-file"
	st.State = "on"
	st.Enabled = true
	st.OwnerPID = lk.Pid
	st.URL = lk.URL
	st.DeviceID = lk.DeviceID
	return st
}

func (c *RemoteControlClient) Get(home string) RemoteControlStatus {
	token := c.readToken(home)
	base := c.resolveBase(home, token)
	if base != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		data := c.getStatusData(ctx, base, token)
		cancel()
		if data != nil {
			st := c.parseStatusData(data)
			c.enrichDevices(home, token, base, &st)
			return st
		}
		c.invalidateBase()
	}
	return c.fallbackFromLock(home)
}

func (c *RemoteControlClient) Set(home string, enabled bool) (RemoteControlStatus, error) {
	token := c.readToken(home)
	base := c.resolveBase(home, token)
	if base == "" {
		return RemoteControlStatus{}, errors.New("未检测到运行中的 Kimi 本地服务，请先打开 Kimi Code Desktop（或 kimi web）后再开关远程控制")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	body, err := rcHTTP(ctx, c.client, http.MethodPost, base+"/api/v1/remote-control", token, map[string]bool{"enabled": enabled})
	if err != nil {
		var apiErr *rcAPIError
		if errors.As(err, &apiErr) {
			if enabled {
				if apiErr.Code == 40928 {
					msg := apiErr.Message
					var det struct {
						PID int `json:"pid"`
					}
					if json.Unmarshal(apiErr.Details, &det) == nil && det.PID > 0 {
						msg = fmt.Sprintf("远程控制已被另一个实例占用 (PID %d)，不能重复开启。可先关闭原实例或在占用方客户端中管理。", det.PID)
					}
					return c.Get(home), errors.New(msg)
				}
				return c.Get(home), fmt.Errorf("开启远程控制失败：%s", apiErr.Message)
			}
			return c.Get(home), fmt.Errorf("关闭远程控制失败：%s", apiErr.Message)
		}
		c.invalidateBase()
		return c.Get(home), fmt.Errorf("远程控制开关请求失败：%s（可能是等待中转超时，请查看当前状态）", friendlyError(err))
	}

	var env struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(body, &env) == nil && env.Data != nil {
		st := c.parseStatusData(env.Data)
		c.enrichDevices(home, token, base, &st)
		return st, nil
	}
	return c.Get(home), nil
}
