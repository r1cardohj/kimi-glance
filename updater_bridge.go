package main

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

var updaterRegistered atomic.Bool

type UpdateStatus struct {
	Version          string `json:"version"`
	Enabled          bool   `json:"enabled"`
	AutoCheck        bool   `json:"autoCheck"`
	AvailableVersion string `json:"availableVersion"`
}

func registerUpdater(iconPNG []byte) {
	mygo.Use(updater.New(updater.Options{
		Interval:      12 * time.Hour,
		Icon:          iconPNG,
		OfferRelaunch: true,
	}))
	updaterRegistered.Store(true)
}

func syncAutoUpdateSetting(auto bool) {
	if updaterRegistered.Load() {
		updater.SetAutomaticChecks(auto)
	}
}

func checkForUpdatesNow() {
	if updaterRegistered.Load() {
		updater.CheckForUpdates()
	}
}

// CheckForUpdates opens the native update window and runs a manual check.
func (m *Monitor) CheckForUpdates() {
	checkForUpdatesNow()
}

// GetUpdateStatus returns version and updater availability for the settings window.
func (m *Monitor) GetUpdateStatus() UpdateStatus {
	if !updaterRegistered.Load() {
		return UpdateStatus{Version: mygo.App.Version()}
	}
	return UpdateStatus{
		Version:          mygo.App.Version(),
		Enabled:          mygo.Updater.Enabled(),
		AutoCheck:        updater.AutomaticChecks(),
		AvailableVersion: updater.AvailableVersion(),
	}
}
