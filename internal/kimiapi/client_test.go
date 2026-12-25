package kimiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryTokens struct {
	mu    sync.Mutex
	value Credentials
}

func (s *memoryTokens) LoadTokens() (Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value, nil
}
func (s *memoryTokens) SaveTokens(c Credentials) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = c
	return nil
}

type memorySessions struct{ value CookieSession }

func (s *memorySessions) LoadSession() (CookieSession, error) { return s.value, nil }
func (s *memorySessions) SaveSession(c CookieSession) error   { s.value = c; return nil }

func TestDeviceFlowAndRefreshAndUsage(t *testing.T) {
	tokens := &memoryTokens{}
	refreshCalls := 0
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/oauth/device_authorization":
			_ = r.ParseForm()
			if r.Form.Get("client_id") != ClientID {
				t.Errorf("client id = %s", r.Form.Get("client_id"))
			}
			fmt.Fprint(w, `{"device_code":"device-secret","user_code":"ABCD-1234","verification_uri":"https://www.kimi.com/code/authorize_device","verification_uri_complete":"https://www.kimi.com/code/authorize_device?user_code=ABCD-1234","expires_in":900,"interval":2}`)
		case "/api/oauth/token":
			_ = r.ParseForm()
			switch r.Form.Get("grant_type") {
			case deviceGrantType:
				polls++
				if polls == 1 {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"error":"authorization_pending"}`)
					return
				}
				fmt.Fprint(w, `{"access_token":"access-from-login","refresh_token":"refresh-from-login","expires_in":3600}`)
			case "refresh_token":
				refreshCalls++
				if r.Form.Get("refresh_token") != "refresh-from-login" {
					t.Errorf("refresh token = %s", r.Form.Get("refresh_token"))
				}
				fmt.Fprint(w, `{"access_token":"access-refreshed","refresh_token":"refresh-rotated","expires_in":3600}`)
			default:
				t.Errorf("unexpected grant: %s", r.Form.Get("grant_type"))
			}
		case "/coding/v1/usages":
			if r.Header.Get("Authorization") == "Bearer access-from-login" && refreshCalls == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				fmt.Fprint(w, `{"message":"expired"}`)
				return
			}
			if r.Header.Get("Authorization") != "Bearer access-refreshed" {
				t.Errorf("authorization = %s", r.Header.Get("Authorization"))
			}
			fmt.Fprint(w, `{"usages":{"limit_month_total":{"used_ratio":0.2,"reset_time":"2030-01-01T00:00:00Z"},"limit_month_code":{"used_ratio":0.08}},"limits":[{"window":{"duration":300,"timeUnit":"TIME_UNIT_MINUTE"},"detail":{"limit":100,"used":35,"remaining":65,"resetTime":"2030-01-01T01:00:00Z"}}]}`)
		case "/coding/v1/me":
			fmt.Fprint(w, `{"user_level_name":"Allegro"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(Profile{Region: "mainland-cn", OAuthHost: srv.URL, APIBase: srv.URL + "/coding/v1", RemoteOrigin: srv.URL}, tokens, nil, "device-test", srv.Client())
	ctx := context.Background()
	flow, err := client.StartDeviceLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if flow.DeviceCode != "device-secret" || flow.Interval != 2 {
		t.Fatalf("flow = %+v", flow)
	}
	encoded, _ := json.Marshal(flow)
	if strings.Contains(string(encoded), "device-secret") {
		t.Fatalf("device code leaked: %s", encoded)
	}

	first, err := client.PollDeviceLogin(ctx, flow)
	if err != nil || first.Status != "pending" {
		t.Fatalf("first poll = %+v, %v", first, err)
	}
	second, err := client.PollDeviceLogin(ctx, flow)
	if err != nil || second.Status != "authenticated" {
		t.Fatalf("second poll = %+v, %v", second, err)
	}

	snap, err := client.FetchUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Limit5h.UsedRatio != 0.35 || snap.MonthTotal.UsedRatio != 0.2 || math.Abs(snap.MonthKimiRatio-0.12) > 1e-9 || snap.PlanName != "Allegro" {
		t.Fatalf("snapshot = %+v", snap)
	}
	if refreshCalls != 1 {
		t.Fatalf("refresh calls = %d, want 1", refreshCalls)
	}
}

func TestSlowDownAndRemoteSessionRetry(t *testing.T) {
	tokens := &memoryTokens{value: Credentials{AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour).Unix(), ExpiresIn: 3600}}
	sessions := &memorySessions{}
	exchanges := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/oauth/token":
			fmt.Fprint(w, `{"error":"slow_down"}`)
		case "/auth/exchange":
			exchanges++
			http.SetCookie(w, &http.Cookie{Name: "rc_session", Value: "abc", Path: "/", HttpOnly: true})
			http.SetCookie(w, &http.Cookie{Name: "rc_theme", Value: "dark", Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/v1/remote/devices":
			if r.Header.Get("Cookie") == "" {
				t.Fatal("missing cookie")
			}
			if exchanges == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"devices":[{"device_id":"pc-1","alias":"Desktop","status":"online","platform":"win32"}]}`)
		case "/auth/me":
			fmt.Fprint(w, `{"user_id":"u1","nickname":"Tester"}`)
		default:
			w.Header().Set("Content-Type", "application/json")
		}
	}))
	defer srv.Close()

	client := NewClient(Profile{Region: "mainland-cn", OAuthHost: srv.URL, APIBase: srv.URL, RemoteOrigin: srv.URL}, tokens, sessions, "dev", srv.Client())
	poll, err := client.PollDeviceLogin(context.Background(), DeviceFlow{DeviceCode: "x", Interval: 5})
	if err != nil || poll.Status != "pending" || poll.Interval != 10 {
		t.Fatalf("slow_down = %+v, %v", poll, err)
	}

	devices, err := client.RemoteDevices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Alias != "Desktop" {
		t.Fatalf("devices = %+v", devices)
	}
	if exchanges != 2 {
		t.Fatalf("exchanges = %d, want 2 after 401 refresh", exchanges)
	}
	session, _ := sessions.LoadSession()
	if !strings.Contains(session.Header, "rc_session=abc") || strings.Contains(session.Header, "HttpOnly") {
		t.Fatalf("cookie header = %q", session.Header)
	}
}
