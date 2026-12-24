package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Settings struct {
	IntervalSec      int    `json:"intervalSec"`
	AlwaysOnTop      bool   `json:"alwaysOnTop"`
	DesktopWidget    bool   `json:"desktopWidget"`
	DesktopAutoAlign bool   `json:"desktopAutoAlign"`
	Theme            string `json:"theme"`
	Opacity          int    `json:"opacity"`
	NotifyEnabled    bool   `json:"notifyEnabled"`
	ApprovalNotify   bool   `json:"approvalNotify"`
	AlertPercent     int    `json:"alertPercent"`
	GlassUI          bool   `json:"glassUI"`
	Expanded         bool   `json:"expanded"`
	HasPosition      bool   `json:"hasPosition"`
	PositionX        int    `json:"positionX"`
	PositionY        int    `json:"positionY"`
	HomeDir          string `json:"homeDir"`
	APIKey           string `json:"apiKey"`
	AutoUpdate       bool   `json:"autoUpdate"`
}

func defaultSettings() Settings {
	return Settings{
		IntervalSec:      60,
		AlwaysOnTop:      true,
		DesktopAutoAlign: true,
		Theme:            "system",
		Opacity:          100,
		NotifyEnabled:    true,
		ApprovalNotify:   true,
		AlertPercent:     80,
		Expanded:         false,
		AutoUpdate:       true,
	}
}

func normalizeSettings(s Settings) Settings {
	if s.IntervalSec < 15 {
		s.IntervalSec = 15
	}
	if s.IntervalSec > 3600 {
		s.IntervalSec = 3600
	}
	switch s.Theme {
	case "dark", "light", "system":
	default:
		s.Theme = "system"
	}
	if s.Opacity < 50 {
		s.Opacity = 50
	}
	if s.Opacity > 100 {
		s.Opacity = 100
	}
	if s.AlertPercent < 50 || s.AlertPercent > 98 {
		s.AlertPercent = 80
	}
	s.HomeDir = strings.TrimSpace(s.HomeDir)
	s.APIKey = strings.TrimSpace(s.APIKey)
	return s
}

func loadSettings(path string) Settings {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	// Decode over defaults so fields added later keep their defaults.
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings()
	}
	return normalizeSettings(s)
}

func saveSettingsFile(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o600)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) || os.IsPermission(err) {
			if werr := os.WriteFile(path, data, perm); werr == nil {
				return nil
			}
		}
		return err
	}
	return nil
}
