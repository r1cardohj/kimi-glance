package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteControlGetAndSet(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, "server.token"), []byte("rc-tok"), 0o600)

	var currentEnabled atomic.Bool
	currentEnabled.Store(true)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rc-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/remote-control":
			if r.Method == http.MethodPost {
				var body struct {
					Enabled *bool `json:"enabled"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Enabled == nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				currentEnabled.Store(*body.Enabled)
			}
			if currentEnabled.Load() {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
					"enabled": true, "state": "on", "url": "https://code-rc.kimi.com/devices/d1/?rc=1",
					"device_id": "d1", "device_name": "my-pc",
				}})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"enabled": false, "state": "off"}})
			}
		case "/api/v1/remote-control/devices":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"devices":     []map[string]any{{"device_id": "d1", "last_remote_access_at": "2026-12-24T11:20:00+08:00"}},
				"max_devices": 8,
			}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := NewRemoteControlClient()
	c.cachedBase = ts.URL

	st := c.Get(home)
	if !st.Available || !st.Enabled || st.State != "on" || st.DeviceName != "my-pc" || st.MaxDevices != 8 || st.LastRemoteAccessAt != "2026-12-24T11:20:00+08:00" {
		t.Fatalf("Get status = %+v", st)
	}

	stOff, err := c.Set(home, false)
	if err != nil || stOff.Enabled || stOff.State != "off" || currentEnabled.Load() {
		t.Fatalf("Set(false) = %+v, err=%v, current=%v", stOff, err, currentEnabled.Load())
	}

	stOn, err := c.Set(home, true)
	if err != nil || !stOn.Enabled || stOn.State != "on" || !currentEnabled.Load() {
		t.Fatalf("Set(true) = %+v, err=%v, current=%v", stOn, err, currentEnabled.Load())
	}
}

func TestRemoteControlConflictCode40928(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, "server.token"), []byte("rc-tok"), 0o600)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			// Even with HTTP 200 envelope, code != 0 must be treated as error
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 40928, "msg": "Remote Control is already running",
				"data": map[string]any{"pid": 12345},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"enabled": false, "state": "off"}})
	}))
	defer ts.Close()

	c := NewRemoteControlClient()
	c.cachedBase = ts.URL
	st, err := c.Set(home, true)
	if err == nil || !strings.Contains(err.Error(), "12345") {
		t.Fatalf("expected conflict error with pid 12345, got st=%+v err=%v", st, err)
	}
	_ = time.Now()
}
