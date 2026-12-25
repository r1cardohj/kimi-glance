package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"kimi-glance/modules/desktopwindow"
)

const (
	compactWidth   = 316
	compactHeight  = 128
	expandedWidth  = 380
	expandedHeight = 600
)

// SnapshotEvent pushes fresh quota and usage snapshots to the widget page.
var SnapshotEvent = mygo.NewEvent[QuotaSnapshot]("snapshot")

// SettingsEvent pushes settings changes to the widget and settings windows.
var SettingsEvent = mygo.NewEvent[Settings]("settings")

// SessionsEvent pushes live session states to the widget page.
var SessionsEvent = mygo.NewEvent[SessionOverview]("sessions")

// RemoteControlEvent pushes remote-control tunnel state to the widget page.
var RemoteControlEvent = mygo.NewEvent[RemoteControlStatus]("remoteControl")

// DesktopLoginEvent pushes desktop OAuth login state changes to open windows.
var DesktopLoginEvent = mygo.NewEvent[DesktopLoginState]("desktopLogin")

// Monitor is bound to the frontend as Monitor.
type Monitor struct {
	mu           sync.RWMutex
	dataDir      string
	settingsPath string
	historyPath  string
	settings     Settings
	history      []HistoryPoint
	snapshot     QuotaSnapshot
	alerted      map[string]bool
	client       *http.Client
	tokens       *tokenManager
	scanner      *SessionScanner

	refreshMu           sync.Mutex
	lastFetch           time.Time
	win                 *mygo.Window
	settingsWin         *mygo.Window
	pinMenuItem         *mygo.MenuItem
	desktopMenuItem     *mygo.MenuItem
	settingsMu          sync.Mutex
	interactWin         *mygo.Window
	interactSessionHint string
	tray                *mygo.Tray
	trayMu              sync.Mutex
	trayIconKey         string
	trayTip             string
	iconPNG             []byte
	trayLogo            image.Image
	sessCollector       *SessionCollector
	sessionOverview     SessionOverview
	sessTrack           map[string]string
	rcClient            *RemoteControlClient
	rcStatus            RemoteControlStatus
	stopCh              chan struct{}
	saveTimer           *time.Timer
	layoutTimer         *time.Timer
	lastDesktopMove     time.Time

	settingBounds   bool
	compactAnchorX  int
	compactAnchorY  int
	hasCompactPos   bool
	expandedDragged bool

	desktopControllerOnce sync.Once
	desktopController     desktopwindow.Controller
	desktopControllerErr  error

	loginMu     sync.Mutex
	loginState  DesktopLoginState
	loginCancel context.CancelFunc
	openURL     func(string) error
}

func NewMonitor(dataDir string, iconPNG []byte) *Monitor {
	settingsPath := filepath.Join(dataDir, "settings.json")
	historyPath := filepath.Join(dataDir, "history.json")
	settings := loadSettings(settingsPath)
	scanner := NewSessionScanner(resolveKimiHome(settings.HomeDir))
	return &Monitor{
		dataDir:         dataDir,
		settingsPath:    settingsPath,
		historyPath:     historyPath,
		settings:        settings,
		history:         loadHistory(historyPath),
		alerted:         make(map[string]bool),
		client:          &http.Client{Timeout: 15 * time.Second},
		tokens:          newTokenManager(&http.Client{Timeout: 15 * time.Second}),
		scanner:         scanner,
		iconPNG:         iconPNG,
		trayLogo:        decodeTrayLogo(iconPNG),
		sessCollector:   NewSessionCollector(),
		sessionOverview: SessionOverview{Items: []SessionItem{}},
		sessTrack:       make(map[string]string),
		rcClient:        NewRemoteControlClient(),
		rcStatus:        RemoteControlStatus{State: "unavailable", Source: "none"},
		stopCh:          make(chan struct{}),
		loginState:      DesktopLoginState{Status: "idle"},
		openURL:         mygo.Shell.OpenExternal,
	}
}

func (m *Monitor) attachWindow(win *mygo.Window, tray *mygo.Tray) {
	m.mu.Lock()
	m.win = win
	m.tray = tray
	m.mu.Unlock()

	m.applyWindowMode(m.getSettings().Expanded, false)
	if err := m.applyWindowPlacement(win, m.getSettings()); err != nil {
		log.Printf("apply window placement: %v", err)
	}
	m.scheduleDesktopLayout(0)

	win.OnMove(func() {
		b := win.Bounds()
		m.mu.Lock()
		if m.settingBounds {
			m.mu.Unlock()
			return
		}
		m.settings.HasPosition = true
		m.settings.PositionX = b.X
		m.settings.PositionY = b.Y
		if m.settings.Expanded {
			m.expandedDragged = true
		} else {
			m.compactAnchorX, m.compactAnchorY = b.X, b.Y
			m.hasCompactPos = true
		}
		isDesktop := m.settings.DesktopWidget
		m.lastDesktopMove = time.Now()
		m.mu.Unlock()
		m.schedulePositionSave()
		if isDesktop {
			m.scheduleDesktopLayout(desktopMoveSettleDelay)
		}
	})

	go m.loop()
}

func (m *Monitor) schedulePositionSave() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saveTimer != nil {
		m.saveTimer.Stop()
	}
	m.saveTimer = time.AfterFunc(1200*time.Millisecond, func() {
		m.mu.RLock()
		s := m.settings
		m.mu.RUnlock()
		_ = saveSettingsFile(m.settingsPath, s)
	})
}

func (m *Monitor) getSettings() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Monitor) loop() {
	ticker := time.NewTicker(20 * time.Second)
	sessTicker := time.NewTicker(4 * time.Second)
	rcTicker := time.NewTicker(5 * time.Second)
	layoutTicker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	defer sessTicker.Stop()
	defer rcTicker.Stop()
	defer layoutTicker.Stop()

	m.refresh(true)
	m.refreshSessions()
	m.refreshRemoteControl()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.refresh(false)
		case <-sessTicker.C:
			m.refreshSessions()
		case <-rcTicker.C:
			m.refreshRemoteControl()
		case <-layoutTicker.C:
			m.applyDesktopLayout(false)
		}
	}
}

func (m *Monitor) refreshSessions() {
	settings := m.getSettings()
	home := resolveKimiHome(settings.HomeDir)
	ov := m.sessCollector.Collect(home, time.Now())

	type alertMsg struct {
		title string
		body  string
	}
	var newAlerts []alertMsg
	nextTrack := make(map[string]string, len(m.sessTrack))

	m.mu.Lock()
	for _, it := range ov.Items {
		if it.Status != "approval" && it.Status != "question" {
			continue
		}
		key := it.Status + "|" + it.Detail
		nextTrack[it.ID] = key
		if m.sessTrack[it.ID] != key {
			head := "Kimi Code 等待审批"
			if it.Status == "question" {
				head = "Kimi Code 等待回答"
			}
			newAlerts = append(newAlerts, alertMsg{title: head, body: it.Title + "\n" + it.Detail})
		}
	}
	m.sessTrack = nextTrack
	m.sessionOverview = ov
	w := m.win
	m.mu.Unlock()

	if w != nil {
		_ = SessionsEvent.Emit(w, ov)
	}
	m.updateTray()

	if settings.NotifyEnabled && settings.ApprovalNotify && len(newAlerts) > 0 {
		for i, a := range newAlerts {
			if i >= 3 {
				break
			}
			n := mygo.NewNotification(mygo.NotificationOptions{
				Title: a.title,
				Body:  a.body,
			})
			n.OnClick(func() {
				m.mu.RLock()
				mw := m.win
				m.mu.RUnlock()
				if mw != nil {
					mw.Show()
					mw.Focus()
				}
			})
			go func(n *mygo.Notification) { _ = n.Show() }(n)
		}
	}
}

func (m *Monitor) refreshRemoteControl() {
	home := resolveKimiHome(m.getSettings().HomeDir)
	st := m.rcClient.Get(home)
	m.mu.Lock()
	m.rcStatus = st
	w := m.win
	m.mu.Unlock()
	if w != nil {
		_ = RemoteControlEvent.Emit(w, st)
	}
}

// GetRemoteControl fetches and returns the current remote-control status.
func (m *Monitor) GetRemoteControl() RemoteControlStatus {
	m.refreshRemoteControl()
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rcStatus
}

// SetRemoteControl starts or stops the Remote Control tunnel via local API.
func (m *Monitor) SetRemoteControl(enabled bool) (RemoteControlStatus, error) {
	home := resolveKimiHome(m.getSettings().HomeDir)
	st, err := m.rcClient.Set(home, enabled)
	m.mu.Lock()
	m.rcStatus = st
	w := m.win
	m.mu.Unlock()
	if w != nil {
		_ = RemoteControlEvent.Emit(w, st)
	}
	if st.State == "starting" || st.State == "stopping" {
		go func() {
			time.Sleep(2 * time.Second)
			m.refreshRemoteControl()
		}()
	}
	return st, err
}

// OpenRemoteControlURL opens the current remote control link in the system browser.
func (m *Monitor) OpenRemoteControlURL() error {
	m.mu.RLock()
	u := m.rcStatus.URL
	m.mu.RUnlock()
	if u == "" {
		u = m.GetRemoteControl().URL
	}
	if u == "" {
		return errors.New("当前没有可打开的远程控制链接")
	}
	return mygo.Shell.OpenExternal(u)
}

// GetSessions returns the latest cached live session overview.
func (m *Monitor) GetSessions() SessionOverview {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ov := m.sessionOverview
	ov.Items = append([]SessionItem(nil), ov.Items...)
	if ov.Items == nil {
		ov.Items = []SessionItem{}
	}
	return ov
}

func (m *Monitor) stop() {
	m.mu.Lock()
	if m.saveTimer != nil {
		m.saveTimer.Stop()
	}
	if m.layoutTimer != nil {
		m.layoutTimer.Stop()
	}
	m.mu.Unlock()
	m.loginMu.Lock()
	if m.loginCancel != nil {
		m.loginCancel()
		m.loginCancel = nil
	}
	m.loginMu.Unlock()
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

// GetSnapshot returns the latest cached snapshot immediately.
func (m *Monitor) GetSnapshot() QuotaSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.copySnapshotLocked()
}

// Refresh runs an immediate quota and local usage refresh.
func (m *Monitor) Refresh() QuotaSnapshot {
	return m.refresh(true)
}

func (m *Monitor) refresh(forceRemote bool) QuotaSnapshot {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	settings := m.getSettings()
	now := time.Now()

	m.mu.RLock()
	lastFetch := m.lastFetch
	prev := m.copySnapshotLocked()
	m.mu.RUnlock()

	remoteDue := forceRemote || !prev.HasData || now.Sub(lastFetch) >= time.Duration(settings.IntervalSec)*time.Second

	home := resolveKimiHome(settings.HomeDir)
	m.scanner.setHomeDir(home)
	local := m.scanner.scan()

	if !remoteDue {
		m.mu.Lock()
		m.snapshot.Local = local
		m.snapshot.Forecast = computeForecast(m.history, m.snapshot.Limit5h, time.Now())
		m.snapshot.NextPollAt = lastFetch.Add(time.Duration(settings.IntervalSec) * time.Second).Format(time.RFC3339)
		snap := m.copySnapshotLocked()
		m.mu.Unlock()
		m.updateTray()
		m.emit(snap)
		return snap
	}

	profile := profileForRegion(detectRegion(home))
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()

	token, err := m.tokens.bearerToken(ctx, home, profile.Region, settings, false)
	var (
		usageRes usagePayloadResult
		planName string
		nick     string
		profErr  error
	)
	if err == nil {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			planName, nick, profErr = fetchProfile(ctx, m.client, profile.BaseURL, token)
		}()

		var raw []byte
		raw, err = fetchUsages(ctx, m.client, profile.BaseURL, token)
		var se *apiStatusError
		if err != nil && errors.As(err, &se) && se.Status == http.StatusUnauthorized {
			freshToken, ferr := m.tokens.bearerToken(ctx, home, profile.Region, settings, true)
			if ferr == nil {
				token = freshToken
				raw, err = fetchUsages(ctx, m.client, profile.BaseURL, token)
			} else if isLoginRequiredErr(ferr) {
				err = ferr
			}
		}
		wg.Wait()
		if err == nil {
			usageRes, err = parseUsagePayload(raw, profile.Region)
		}
		if err == nil && profErr != nil {
			var pse *apiStatusError
			if errors.As(profErr, &pse) && pse.Status == http.StatusUnauthorized {
				planName, nick, profErr = fetchProfile(ctx, m.client, profile.BaseURL, token)
			}
		}
	}

	m.mu.Lock()
	m.lastFetch = time.Now()
	m.snapshot.Local = local
	m.snapshot.NextPollAt = m.lastFetch.Add(time.Duration(settings.IntervalSec) * time.Second).Format(time.RFC3339)
	m.snapshot.Region = profile.Region
	m.snapshot.Notices = nil

	if err != nil {
		m.snapshot.OK = false
		m.snapshot.Error = friendlyError(err)
		m.snapshot.NeedsLogin = isLoginRequiredErr(err)
		m.snapshot.Forecast = computeForecast(m.history, m.snapshot.Limit5h, now)
		if !m.snapshot.HasData {
			m.snapshot.HasData = false
		}
	} else {
		m.snapshot.HasData = true
		m.snapshot.OK = true
		m.snapshot.Error = ""
		m.snapshot.NeedsLogin = false
		m.snapshot.FetchedAt = now.Format(time.RFC3339)
		m.snapshot.Limit5h = usageRes.Limit5h
		m.snapshot.Limit7d = usageRes.Limit7d
		m.snapshot.MonthTotal = usageRes.MonthTotal
		m.snapshot.MonthCode = usageRes.MonthCode
		m.snapshot.MonthKimiRatio = usageRes.MonthKimiRatio
		m.snapshot.Extra = usageRes.Extra
		if planName != "" {
			m.snapshot.PlanName = planName
		} else if m.snapshot.PlanName == "" {
			m.snapshot.PlanName = "Kimi Code"
		}
		if nick != "" {
			m.snapshot.Nickname = nick
		}
		if profErr != nil {
			m.snapshot.ProfileError = friendlyError(profErr)
		} else {
			m.snapshot.ProfileError = ""
		}
		m.history, _ = appendHistory(m.history, HistoryPoint{
			Time:       now.UnixMilli(),
			Ratio5h:    m.snapshot.Limit5h.UsedRatio,
			RatioMonth: m.snapshot.MonthTotal.UsedRatio,
		}, now)
		m.snapshot.History = recentHistory(m.history, now)
		m.snapshot.Forecast = computeForecast(m.history, m.snapshot.Limit5h, now)
		m.checkAlertsLocked(&m.snapshot, settings)
	}

	snap := m.copySnapshotLocked()
	hist := append([]HistoryPoint(nil), m.history...)
	m.mu.Unlock()

	if err == nil {
		saveHistory(m.historyPath, hist)
		m.sendAlertNotifications(snap.Notices)
	}
	m.updateTray()
	m.emit(snap)
	return snap
}

func (m *Monitor) copySnapshotLocked() QuotaSnapshot {
	s := m.snapshot
	s.History = recentHistory(m.history, time.Now())
	if s.Local.Models == nil {
		s.Local.Models = []ModelStat{}
	}
	if s.Local.Projects == nil {
		s.Local.Projects = []ProjectStat{}
	}
	if s.Local.Daily == nil {
		s.Local.Daily = []DayStat{}
	}
	if s.Notices == nil {
		s.Notices = []string{}
	}
	return s
}

func friendlyError(err error) string {
	var se *apiStatusError
	if errors.As(err, &se) {
		return se.Message
	}
	msg := err.Error()
	if strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "Client.Timeout") {
		return "请求 Kimi 服务器超时，请检查网络连接"
	}
	return msg
}

func (m *Monitor) checkAlertsLocked(snap *QuotaSnapshot, settings Settings) {
	if !settings.NotifyEnabled {
		return
	}
	type check struct {
		kind  string
		label string
		win   QuotaWindow
	}
	checks := []check{{"5h", "5 小时", snap.Limit5h}}
	if snap.MonthTotal.Present {
		checks = append(checks, check{"month", "月度", snap.MonthTotal})
	}

	thresholdSet := map[int]bool{settings.AlertPercent: true, 95: true}
	thresholds := make([]int, 0, len(thresholdSet))
	for t := range thresholdSet {
		thresholds = append(thresholds, t)
	}
	sort.Ints(thresholds)

	for _, c := range checks {
		if !c.win.Present {
			continue
		}
		prefix := c.kind + "|"
		validPrefix := prefix + c.win.ResetTime + "|"
		for k := range m.alerted {
			if strings.HasPrefix(k, prefix) && !strings.HasPrefix(k, validPrefix) {
				delete(m.alerted, k)
			}
		}
		pct := c.win.UsedRatio * 100
		for _, t := range thresholds {
			key := validPrefix + strconv.Itoa(t)
			if pct >= float64(t) {
				if !m.alerted[key] {
					m.alerted[key] = true
					snap.Notices = append(snap.Notices, fmt.Sprintf("%s额度已使用 %.1f%%", c.label, pct))
				}
			} else if pct < float64(t)-2 {
				delete(m.alerted, key)
			}
		}
	}
}

func (m *Monitor) sendAlertNotifications(notices []string) {
	if len(notices) == 0 {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title: "Kimi Glance 额度提醒",
		Body:  strings.Join(notices, "\n"),
	})
	if len(m.iconPNG) > 0 {
		n = mygo.NewNotification(mygo.NotificationOptions{
			Title: "Kimi Glance 额度提醒",
			Body:  strings.Join(notices, "\n"),
			Image: m.iconPNG,
		})
	}
	n.OnClick(func() {
		m.mu.RLock()
		w := m.win
		m.mu.RUnlock()
		if w != nil {
			w.Show()
			w.Focus()
		}
	})
	go func() { _ = n.Show() }()
}

func (m *Monitor) updateTray() {
	m.mu.RLock()
	tray := m.tray
	snap := m.snapshot
	ov := m.sessionOverview
	fallback := m.iconPNG
	logo := m.trayLogo
	m.mu.RUnlock()
	if tray == nil {
		return
	}

	m.trayMu.Lock()
	defer m.trayMu.Unlock()

	tip := formatTrayTooltip(snap, ov)
	if tip != m.trayTip {
		tray.SetToolTip(tip)
		m.trayTip = tip
	}

	if trayIconIsTemplate() {
		if m.trayIconKey != "template" {
			if pngBytes, err := renderTrayTemplatePNG(); err == nil && tray.SetIcon(pngBytes, true) == nil {
				m.trayIconKey = "template"
			}
		}
		return
	}

	if !snap.Limit5h.Present {
		if m.trayIconKey != "default" {
			if len(fallback) > 0 && tray.SetIcon(fallback, false) == nil {
				m.trayIconKey = "default"
			}
		}
		return
	}

	remaining := 1 - clampUnit(snap.Limit5h.UsedRatio)
	key := trayRingIconKey(remaining)
	if key == m.trayIconKey {
		return
	}
	pngBytes, err := renderTrayRingPNG(remaining, logo)
	if err != nil {
		return
	}
	if err := tray.SetIcon(pngBytes, false); err == nil {
		m.trayIconKey = key
	}
}

func (m *Monitor) emit(snap QuotaSnapshot) {
	m.mu.RLock()
	w := m.win
	m.mu.RUnlock()
	if w != nil {
		_ = SnapshotEvent.Emit(w, snap)
	}
}

// GetSettings returns the persisted settings.
func (m *Monitor) GetSettings() Settings {
	return m.getSettings()
}

func applyGlassVibrancy(w *mygo.Window, enabled bool) {
	if w == nil {
		return
	}
	if enabled {
		w.SetVibrancy(mygo.VibrancyHUD)
	} else {
		w.SetVibrancy(mygo.VibrancyNone)
	}
}

func effectiveAlwaysOnTop(s Settings) bool {
	return s.AlwaysOnTop && !s.DesktopWidget
}

// DesktopWidgetAvailable reports whether this build supports macOS desktop widgets.
func (m *Monitor) DesktopWidgetAvailable() bool {
	return runtime.GOOS == "darwin"
}

func (m *Monitor) getDesktopController() (desktopwindow.Controller, error) {
	m.desktopControllerOnce.Do(func() {
		m.desktopController, m.desktopControllerErr = desktopwindow.NewController()
	})
	return m.desktopController, m.desktopControllerErr
}

func (m *Monitor) applyWindowPlacement(w *mygo.Window, s Settings) error {
	if w == nil {
		return nil
	}
	var controller desktopwindow.Controller
	if s.DesktopWidget {
		var err error
		controller, err = m.getDesktopController()
		if err != nil {
			return err
		}
	}
	w.SetVisibleOnAllWorkspaces(s.DesktopWidget)
	w.SetAlwaysOnTop(effectiveAlwaysOnTop(s))
	if controller != nil {
		controller.SetDesktopLevel(w)
	} else {
		m.stopDesktopLayoutTimer()
	}
	return nil
}

// SaveSettings validates and persists settings, applying appearance changes live.
func (m *Monitor) SaveSettings(next Settings) (Settings, error) {
	m.mu.RLock()
	current := m.settings
	w := m.win
	m.mu.RUnlock()
	if next.DesktopWidget && !m.DesktopWidgetAvailable() {
		return current, errors.New("桌面组件模式目前仅支持 macOS")
	}
	if next.DesktopWidget && w != nil {
		if _, err := m.getDesktopController(); err != nil {
			return current, fmt.Errorf("初始化桌面组件模式失败: %w", err)
		}
	}

	m.mu.Lock()
	next = normalizeSettings(next)
	next.Expanded = current.Expanded
	next.HasPosition = current.HasPosition
	next.PositionX = current.PositionX
	next.PositionY = current.PositionY
	m.settings = next
	m.mu.Unlock()

	if err := saveSettingsFile(m.settingsPath, next); err != nil {
		m.mu.Lock()
		m.settings = current
		m.mu.Unlock()
		return current, err
	}
	if err := m.applyWindowPlacement(w, next); err != nil {
		m.stopDesktopLayoutTimer()
		m.mu.Lock()
		m.settings = current
		m.mu.Unlock()
		_ = saveSettingsFile(m.settingsPath, current)
		_ = m.applyWindowPlacement(w, current)
		return current, err
	}
	if next.DesktopWidget {
		m.scheduleDesktopLayout(0)
	}
	syncAutoUpdateSetting(next.AutoUpdate)

	m.mu.RLock()
	sw := m.settingsWin
	iw := m.interactWin
	pinItem := m.pinMenuItem
	desktopItem := m.desktopMenuItem
	m.mu.RUnlock()
	if w != nil {
		w.SetOpacity(float64(next.Opacity) / 100)
		applyGlassVibrancy(w, next.GlassUI)
		_ = SettingsEvent.Emit(w, next)
	}
	if pinItem != nil {
		pinItem.SetChecked(next.AlwaysOnTop)
		pinItem.SetEnabled(!next.DesktopWidget)
	}
	if desktopItem != nil {
		desktopItem.SetChecked(next.DesktopWidget)
	}
	if sw != nil {
		_ = SettingsEvent.Emit(sw, next)
	}
	if iw != nil {
		applyGlassVibrancy(iw, next.GlassUI)
		_ = SettingsEvent.Emit(iw, next)
	}
	return next, nil
}

// OpenSettings opens (or focuses) the standalone settings window.
func (m *Monitor) OpenSettings() error {
	m.settingsMu.Lock()
	defer m.settingsMu.Unlock()

	m.mu.Lock()
	if m.settingsWin != nil {
		sw := m.settingsWin
		m.mu.Unlock()
		sw.Show()
		sw.Focus()
		return nil
	}
	m.mu.Unlock()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Kimi Glance 设置",
		Width:           380,
		Height:          660,
		MinWidth:        340,
		MinHeight:       440,
		DisableMaximize: true,
		BackgroundColor: "light-dark(#ffffff, #161616)",
		StateKey:        "settings-window",
		URL:             "/?view=settings",
	})
	_ = win.SetIcon(iconPNG)
	win.OnClosed(func() {
		m.mu.Lock()
		if m.settingsWin == win {
			m.settingsWin = nil
		}
		m.mu.Unlock()
	})

	m.mu.Lock()
	m.settingsWin = win
	m.mu.Unlock()
	return nil
}

// CloseSettings closes the standalone settings window if it is open.
func (m *Monitor) CloseSettings() {
	m.settingsMu.Lock()
	defer m.settingsMu.Unlock()
	m.mu.Lock()
	sw := m.settingsWin
	m.settingsWin = nil
	m.mu.Unlock()
	if sw != nil {
		sw.Close()
	}
}

// SetExpanded switches between the compact bar and the full detail panel.
func (m *Monitor) SetExpanded(expanded bool) (Settings, error) {
	m.applyWindowMode(expanded, true)
	m.mu.RLock()
	s := m.settings
	m.mu.RUnlock()
	err := saveSettingsFile(m.settingsPath, s)
	return s, err
}

func (m *Monitor) applyWindowMode(expanded bool, clampPos bool) {
	m.mu.RLock()
	w := m.win
	glass := m.settings.GlassUI
	prevExpanded := m.settings.Expanded
	hasPos := m.settings.HasPosition
	px, py := m.settings.PositionX, m.settings.PositionY
	anchorX, anchorY, hasAnchor := m.compactAnchorX, m.compactAnchorY, m.hasCompactPos
	expDragged := m.expandedDragged
	m.mu.RUnlock()
	if w == nil {
		m.mu.Lock()
		m.settings.Expanded = expanded
		m.mu.Unlock()
		return
	}
	width, height := compactWidth, compactHeight
	if expanded {
		width, height = expandedWidth, expandedHeight
	}

	applyGlassVibrancy(w, glass)

	x, y := px, py
	if !hasPos {
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		x = wa.X + wa.Width - width - 24
		y = wa.Y + 24
		clampPos = true
	} else if expanded {
		if !prevExpanded {
			b := w.Bounds()
			x, y = b.X, b.Y
			anchorX, anchorY, hasAnchor = x, y, true
		} else if hasAnchor {
			x, y = anchorX, anchorY
		}
	} else if prevExpanded {
		if !expDragged && hasAnchor {
			x, y = anchorX, anchorY
		} else {
			b := w.Bounds()
			x, y = b.X, b.Y
		}
	}
	if clampPos {
		x, y = clampWindowPosition(x, y, width, height)
	}

	m.mu.Lock()
	m.settingBounds = true
	m.mu.Unlock()
	w.SetBounds(mygo.Rectangle{X: x, Y: y, Width: width, Height: height})
	m.mu.Lock()
	m.settingBounds = false
	m.expandedDragged = false
	m.settings.Expanded = expanded
	m.settings.PositionX = x
	m.settings.PositionY = y
	m.settings.HasPosition = true
	if !expanded {
		m.compactAnchorX, m.compactAnchorY = x, y
		m.hasCompactPos = true
	}
	m.mu.Unlock()
}

func clampWindowPosition(x, y, w, h int) (int, int) {
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return x, y
	}
	bestIdx := 0
	bestOverlap := -1
	cx, cy := x+w/2, y+h/2
	for i, d := range displays {
		wa := d.WorkArea
		ix1, iy1 := maxInt(x, wa.X), maxInt(y, wa.Y)
		ix2, iy2 := minInt(x+w, wa.X+wa.Width), minInt(y+h, wa.Y+wa.Height)
		overlap := 0
		if ix2 > ix1 && iy2 > iy1 {
			overlap = (ix2 - ix1) * (iy2 - iy1)
		}
		if cx >= wa.X && cx < wa.X+wa.Width && cy >= wa.Y && cy < wa.Y+wa.Height {
			overlap += 1_000_000_000
		}
		if overlap > bestOverlap {
			bestOverlap = overlap
			bestIdx = i
		}
	}
	wa := displays[bestIdx].WorkArea
	if x < wa.X {
		x = wa.X
	}
	if y < wa.Y {
		y = wa.Y
	}
	if x+w > wa.X+wa.Width {
		x = maxInt(wa.X, wa.X+wa.Width-w)
	}
	if y+h > wa.Y+wa.Height {
		y = maxInt(wa.Y, wa.Y+wa.Height-h)
	}
	return x, y
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// HideWindow hides the widget to the system tray.
func (m *Monitor) HideWindow() error {
	m.mu.RLock()
	w := m.win
	m.mu.RUnlock()
	if w != nil {
		w.Hide()
	}
	return nil
}

// ToggleVisibility shows and focuses, or hides, the widget window.
func (m *Monitor) ToggleVisibility() {
	m.mu.RLock()
	w := m.win
	m.mu.RUnlock()
	if w == nil {
		return
	}
	if w.IsVisible() {
		w.Hide()
	} else {
		w.Show()
		w.Focus()
	}
}

// OpenConsole opens the Kimi Code Console in the default browser.
func (m *Monitor) OpenConsole() error {
	s := m.getSettings()
	home := resolveKimiHome(s.HomeDir)
	p := profileForRegion(detectRegion(home))
	return mygo.Shell.OpenExternal(p.SiteURL + "/code/console")
}

// OpenSubscription opens the membership subscription and Extra Usage page.
func (m *Monitor) OpenSubscription() error {
	s := m.getSettings()
	home := resolveKimiHome(s.HomeDir)
	p := profileForRegion(detectRegion(home))
	return mygo.Shell.OpenExternal(p.SiteURL + "/membership/subscription?tab=quota")
}

// QuitApp exits the monitor from the tray.
func (m *Monitor) QuitApp() {
	m.stop()
	mygo.App.Quit()
}
