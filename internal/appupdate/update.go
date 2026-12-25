package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Manifest struct {
	VersionName string `json:"versionName"`
	VersionCode int64  `json:"versionCode"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	Notes       string `json:"notes"`
	MinSDK      int    `json:"minSdk"`
}

func newHTTPSClient(timeout time.Duration) *http.Client {
	if timeout < 0 {
		timeout = 20 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("重定向次数过多")
			}
			if req.URL.Scheme != "https" {
				return errors.New("更新下载拒绝跳转到非 HTTPS 地址")
			}
			return nil
		},
	}
}

func validHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func validSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func FetchManifest(ctx context.Context, client *http.Client, rawURL string) (Manifest, error) {
	if !validHTTPSURL(rawURL) {
		return Manifest{}, errors.New("更新清单地址必须是 HTTPS")
	}
	if client == nil {
		client = newHTTPSClient(15 * time.Second)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Manifest{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Manifest{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Manifest{}, fmt.Errorf("获取更新清单失败 (HTTP %d)", resp.StatusCode)
	}
	var m Manifest
	if err := jsonDecodeLimited(resp.Body, 1<<20, &m); err != nil {
		return Manifest{}, err
	}
	if m.VersionCode <= 0 || m.VersionName == "" {
		return Manifest{}, errors.New("更新清单缺少版本信息")
	}
	if !validHTTPSURL(m.URL) {
		return Manifest{}, errors.New("更新清单下载地址无效")
	}
	if !validSHA256Hex(m.SHA256) {
		return Manifest{}, errors.New("更新清单校验值无效")
	}
	return m, nil
}

func DownloadAPK(ctx context.Context, client *http.Client, rawURL, expectedSHA256, destDir string, onProgress func(downloaded, total int64)) (string, error) {
	if !validHTTPSURL(rawURL) {
		return "", errors.New("APK 下载地址必须是 HTTPS")
	}
	if !validSHA256Hex(expectedSHA256) {
		return "", errors.New("APK 校验值无效")
	}
	if client == nil {
		client = newHTTPSClient(0)
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", err
	}
	tmpPath := filepath.Join(destDir, "kimi-glance-update.apk.part")
	finalPath := filepath.Join(destDir, "kimi-glance-update.apk")
	_ = os.Remove(tmpPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", friendlyDownloadErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载安装包失败 (HTTP %d)", resp.StatusCode)
	}

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	buf := make([]byte, 64*1024)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				_ = os.Remove(tmpPath)
				return "", werr
			}
			_, _ = h.Write(buf[:n])
			written += int64(n)
			if onProgress != nil {
				onProgress(written, resp.ContentLength)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return "", friendlyDownloadErr(readErr)
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	got := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	if !strings.EqualFold(got, expectedSHA256) {
		_ = os.Remove(tmpPath)
		return "", errors.New("安装包校验失败（SHA-256 不匹配），已删除下载文件")
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}

func friendlyDownloadErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("下载超时：当前网络较慢，请切换网络或稍后重试")
	}
	msg := err.Error()
	if strings.Contains(strings.ToLower(msg), "timeout") {
		return errors.New("下载超时：当前网络较慢，请切换网络或稍后重试")
	}
	return err
}
