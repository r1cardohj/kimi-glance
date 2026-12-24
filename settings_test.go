package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopWidgetSettings(t *testing.T) {
	s := defaultSettings()
	if s.DesktopWidget {
		t.Fatal("desktop widget mode should default to false")
	}
	if !s.DesktopAutoAlign {
		t.Fatal("desktop auto-align should default to enabled")
	}
	if !effectiveAlwaysOnTop(s) {
		t.Fatal("default settings should keep always-on-top enabled")
	}

	s.DesktopWidget = true
	if effectiveAlwaysOnTop(s) {
		t.Fatal("desktop widget mode should suppress always-on-top")
	}
	if !s.AlwaysOnTop {
		t.Fatal("desktop widget mode should preserve the configured always-on-top preference")
	}

	s.AlwaysOnTop = false
	if effectiveAlwaysOnTop(s) {
		t.Fatal("always-on-top should stay disabled when both modes are off")
	}
}

func TestLoadSettingsWithoutDesktopWidgetField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"alwaysOnTop":false,"positionX":321,"positionY":123,"hasPosition":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettings(path)
	if s.DesktopWidget {
		t.Fatal("legacy settings unexpectedly enabled desktop widget mode")
	}
	if !s.DesktopAutoAlign {
		t.Fatal("legacy settings should inherit default auto-align")
	}
	if s.AlwaysOnTop || !s.HasPosition || s.PositionX != 321 || s.PositionY != 123 {
		t.Fatalf("legacy settings were not preserved: %+v", s)
	}
}
