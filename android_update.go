package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kimi-glance/internal/appupdate"
)

const defaultAndroidUpdateManifestURL = "https://github.com/r1cardohj/kimi-glance/releases/latest/download/android-update.json"

type AndroidUpdateInfo struct {
	CurrentVersionName string `json:"currentVersionName"`
	CurrentVersionCode int64  `json:"currentVersionCode"`
	LatestVersionName  string `json:"latestVersionName"`
	LatestVersionCode  int64  `json:"latestVersionCode"`
	HasUpdate          bool   `json:"hasUpdate"`
	URL                string `json:"url"`
	SHA256             string `json:"sha256"`
	Notes              string `json:"notes"`
}

type AndroidUpdateStatus struct {
	Status     string `json:"status"`
	Progress   int    `json:"progress"`
	Downloaded int64  `json:"downloadedBytes"`
	Total      int64  `json:"totalBytes"`
	Path       string `json:"path"`
	Message    string `json:"message"`
	URL        string `json:"url"`
}

func (s *AndroidService) setUpdateStatus(st AndroidUpdateStatus) {
	s.updateMu.Lock()
	s.updateStatus = st
	s.updateMu.Unlock()
}

func (s *AndroidService) GetAndroidVersion() (string, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return "", err
	}
	rawVer, err := b.GetAppVersion()
	if err != nil {
		return "", err
	}
	var cur struct {
		VersionName string `json:"versionName"`
	}
	if err := json.Unmarshal([]byte(rawVer), &cur); err != nil {
		return "", err
	}
	return cur.VersionName, nil
}

func (s *AndroidService) CheckAndroidUpdate() (AndroidUpdateInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	return s.checkAndroidUpdateAt(ctx, defaultAndroidUpdateManifestURL)
}

func (s *AndroidService) checkAndroidUpdateAt(ctx context.Context, manifestURL string) (AndroidUpdateInfo, error) {
	b, err := s.nativeBridge()
	if err != nil {
		return AndroidUpdateInfo{}, err
	}
	rawVer, err := b.GetAppVersion()
	if err != nil {
		return AndroidUpdateInfo{}, err
	}
	var cur struct {
		VersionName string `json:"versionName"`
		VersionCode int64  `json:"versionCode"`
	}
	if err := json.Unmarshal([]byte(rawVer), &cur); err != nil {
		return AndroidUpdateInfo{}, err
	}

	sep := "?"
	if strings.Contains(manifestURL, "?") {
		sep = "&"
	}
	fetchURL := manifestURL + sep + "t=" + strconv.FormatInt(time.Now().UnixNano(), 10)
	m, err := appupdate.FetchManifest(ctx, s.updateHTTPClient, fetchURL)
	if err != nil {
		return AndroidUpdateInfo{}, err
	}

	return AndroidUpdateInfo{
		CurrentVersionName: cur.VersionName,
		CurrentVersionCode: cur.VersionCode,
		LatestVersionName:  m.VersionName,
		LatestVersionCode:  m.VersionCode,
		HasUpdate:          m.VersionCode > cur.VersionCode,
		URL:                m.URL,
		SHA256:             m.SHA256,
		Notes:              strings.TrimSpace(m.Notes),
	}, nil
}

func validUpdateDownloadURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func (s *AndroidService) StartAndroidUpdateDownload(rawURL, sha256Hex string) error {
	if !validUpdateDownloadURL(rawURL) {
		return errors.New("更新安装包地址无效")
	}
	s.updateMu.Lock()
	if s.updateStatus.Status == "downloading" {
		s.updateMu.Unlock()
		return nil
	}
	s.updateStatus = AndroidUpdateStatus{Status: "downloading", Progress: 0, URL: rawURL, Message: "正在连接下载…"}
	s.updateMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		s.runAndroidUpdateDownload(ctx, rawURL, sha256Hex)
	}()
	return nil
}

func (s *AndroidService) runAndroidUpdateDownload(ctx context.Context, rawURL, sha256Hex string) {
	b, err := s.nativeBridge()
	if err != nil {
		s.setUpdateStatus(AndroidUpdateStatus{Status: "error", Message: err.Error(), URL: rawURL})
		return
	}
	cacheDir, err := b.CacheDir()
	if err != nil {
		s.setUpdateStatus(AndroidUpdateStatus{Status: "error", Message: err.Error(), URL: rawURL})
		return
	}
	dir := filepath.Join(cacheDir, "update-apks")
	if oldFiles, _ := filepath.Glob(filepath.Join(dir, "*.apk")); len(oldFiles) > 0 {
		for _, f := range oldFiles {
			_ = os.Remove(f)
		}
	}

	path, err := appupdate.DownloadAPK(ctx, s.updateHTTPClient, rawURL, sha256Hex, dir, func(downloaded, total int64) {
		pct := 0
		if total > 0 {
			pct = int(downloaded * 100 / total)
			if pct > 99 {
				pct = 99
			}
		}
		s.updateMu.Lock()
		s.updateStatus.Downloaded = downloaded
		s.updateStatus.Total = total
		s.updateStatus.Progress = pct
		s.updateStatus.Message = "正在下载安装包…"
		s.updateMu.Unlock()
	})
	if err != nil {
		s.setUpdateStatus(AndroidUpdateStatus{Status: "error", Message: err.Error(), URL: rawURL})
		return
	}
	var size int64
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
	}
	s.setUpdateStatus(AndroidUpdateStatus{
		Status: "downloaded", Progress: 100, Downloaded: size, Total: size,
		Path: path, URL: rawURL, Message: "安装包已下载并通过完整性校验",
	})
}

func (s *AndroidService) GetAndroidUpdateStatus() (AndroidUpdateStatus, error) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	st := s.updateStatus
	if st.Status == "" {
		st.Status = "idle"
	}
	return st, nil
}

func (s *AndroidService) InstallAndroidUpdate() error {
	b, err := s.nativeBridge()
	if err != nil {
		return err
	}
	s.updateMu.Lock()
	st := s.updateStatus
	s.updateMu.Unlock()
	if st.Status != "downloaded" || st.Path == "" {
		return errors.New("安装包尚未下载完成")
	}
	return b.InstallApk(st.Path)
}
