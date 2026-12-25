package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"kimi-glance/modules/androidwidget"
)

type fakeUpdateBridge struct {
	androidwidget.Bridge
	versionJSON string
	cacheDir    string
	mu          sync.Mutex
	installed   []string
	installErr  error
}

func (f *fakeUpdateBridge) GetAppVersion() (string, error) { return f.versionJSON, nil }
func (f *fakeUpdateBridge) CacheDir() (string, error)      { return f.cacheDir, nil }
func (f *fakeUpdateBridge) InstallApk(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.installErr != nil {
		return f.installErr
	}
	f.installed = append(f.installed, path)
	return nil
}

func (f *fakeUpdateBridge) installedCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.installed...)
}

func newTestUpdateService(fb *fakeUpdateBridge, client *http.Client) *AndroidService {
	s := &AndroidService{bridge: fb, updateHTTPClient: client}
	s.once.Do(func() {})
	return s
}

func TestAndroidUpdateFullFlowAndInstall(t *testing.T) {
	apkBytes := []byte("release-apk-binary-content-1234567890")
	sum := sha256.Sum256(apkBytes)
	sumHex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"versionName": "1.1.5", "versionCode": 10105,
				"url": srv.URL + "/apk", "sha256": sumHex, "notes": "修复与体验优化",
			})
		case "/apk":
			_, _ = w.Write(apkBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	fb := &fakeUpdateBridge{versionJSON: `{"versionName":"1.1.4","versionCode":10104}`, cacheDir: t.TempDir()}
	s := newTestUpdateService(fb, srv.Client())
	ctx := context.Background()

	info, err := s.checkAndroidUpdateAt(ctx, srv.URL+"/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.LatestVersionCode != 10105 || info.CurrentVersionCode != 10104 || info.SHA256 != sumHex {
		t.Fatalf("unexpected update info: %+v", info)
	}

	fbSame := &fakeUpdateBridge{versionJSON: `{"versionName":"1.1.5","versionCode":10105}`, cacheDir: t.TempDir()}
	sSame := newTestUpdateService(fbSame, srv.Client())
	infoSame, err := sSame.checkAndroidUpdateAt(ctx, srv.URL+"/manifest.json")
	if err != nil || infoSame.HasUpdate {
		t.Fatalf("expected no update at same version, got %+v, %v", infoSame, err)
	}

	if err := s.InstallAndroidUpdate(); err == nil {
		t.Fatal("expected install error before download")
	}

	s.setUpdateStatus(AndroidUpdateStatus{Status: "downloading", URL: info.URL})
	s.runAndroidUpdateDownload(ctx, info.URL, info.SHA256)
	st, err := s.GetAndroidUpdateStatus()
	if err != nil || st.Status != "downloaded" || st.Path == "" {
		t.Fatalf("expected downloaded state, got %+v, %v", st, err)
	}
	if err := s.InstallAndroidUpdate(); err != nil {
		t.Fatal(err)
	}
	calls := fb.installedCalls()
	if len(calls) != 1 || calls[0] != st.Path {
		t.Fatalf("expected InstallApk called with %s, got %v", st.Path, calls)
	}

	fb.installErr = assertErr("请在打开的系统设置页允许「安装未知应用」，然后返回本 App 再次点击「立即安装」")
	if err := s.InstallAndroidUpdate(); err == nil || !strings.Contains(err.Error(), "安装未知应用") {
		t.Fatalf("expected permission hint passthrough, got %v", err)
	}
}

func TestAndroidUpdateSHA256MismatchBlocksInstall(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("corrupted-apk"))
	}))
	defer srv.Close()
	fb := &fakeUpdateBridge{versionJSON: `{"versionName":"1.1.4","versionCode":10104}`, cacheDir: t.TempDir()}
	s := newTestUpdateService(fb, srv.Client())
	s.setUpdateStatus(AndroidUpdateStatus{Status: "downloading", URL: srv.URL + "/apk"})
	s.runAndroidUpdateDownload(context.Background(), srv.URL+"/apk", strings.Repeat("0", 64))
	st, _ := s.GetAndroidUpdateStatus()
	if st.Status != "error" || !strings.Contains(st.Message, "SHA-256") {
		t.Fatalf("expected sha mismatch error state, got %+v", st)
	}
	if err := s.InstallAndroidUpdate(); err == nil {
		t.Fatal("must not install after failed download")
	}
	if len(fb.installedCalls()) != 0 {
		t.Fatal("InstallApk must not be invoked on bad download")
	}
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestStartDownloadValidatesHost(t *testing.T) {
	s := &AndroidService{}
	if err := s.StartAndroidUpdateDownload("http://github.com/x.apk", strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected http scheme rejection")
	}
	if err := s.StartAndroidUpdateDownload("https://evil.example.com/x.apk", strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected untrusted host rejection")
	}
}
