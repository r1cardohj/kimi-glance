package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchManifestAndDownloadAPK(t *testing.T) {
	apkBytes := []byte("fake-android-apk-payload-0123456789")
	sum := sha256.Sum256(apkBytes)
	sumHex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(Manifest{
				VersionName: "1.1.5", VersionCode: 10105,
				URL: srv.URL + "/app.apk", SHA256: sumHex, Notes: "测试更新",
			})
		case "/app.apk":
			w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			_, _ = w.Write(apkBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	m, err := FetchManifest(ctx, srv.Client(), srv.URL+"/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if m.VersionCode != 10105 || m.VersionName != "1.1.5" || m.SHA256 != sumHex {
		t.Fatalf("unexpected manifest: %+v", m)
	}

	dir := t.TempDir()
	progressCalls := 0
	gotPath, err := DownloadAPK(ctx, srv.Client(), m.URL, m.SHA256, dir, func(d, total int64) {
		progressCalls++
		if total > 0 && d > total {
			t.Errorf("downloaded %d > total %d", d, total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(gotPath) != "kimi-glance-update.apk" || progressCalls == 0 {
		t.Fatalf("unexpected result path=%s progressCalls=%d", gotPath, progressCalls)
	}
	content, _ := os.ReadFile(gotPath)
	if string(content) != string(apkBytes) {
		t.Fatal("downloaded content mismatch")
	}
	if _, err := os.Stat(gotPath + ".part"); !os.IsNotExist(err) {
		t.Fatalf("leftover .part file or unexpected err: %v", err)
	}
}

func TestDownloadSHA256MismatchRemovesPartial(t *testing.T) {
	payload := []byte("payload-that-will-not-match")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	_, err := DownloadAPK(context.Background(), srv.Client(), srv.URL+"/a.apk", strings.Repeat("0", 64), dir, nil)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected sha mismatch error, got %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("expected empty dir after hash mismatch, got %v", entries)
	}
}

func TestRejectsNonHTTPSAndBadManifest(t *testing.T) {
	if _, err := FetchManifest(context.Background(), nil, "http://example.com/m.json"); err == nil {
		t.Fatal("expected non-https manifest rejection")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"versionName":"1.2.3","versionCode":10203,"url":"http://insecure.example/a.apk","sha256":"` + strings.Repeat("a", 64) + `"}`))
	}))
	defer srv.Close()
	if _, err := FetchManifest(context.Background(), srv.Client(), srv.URL+"/m.json"); err == nil {
		t.Fatal("expected insecure apk url in manifest to be rejected")
	}
}
