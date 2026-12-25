package main

import (
	_ "embed"
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
)

//go:embed resources/icon.png
var iconPNG []byte

//go:embed resources/tray.png
var trayPNG []byte

func main() {
	if runtime.GOOS == "android" {
		runAndroidApp()
		return
	}
	if os.Getenv("MYGO_GENERATE") == "" {
		registerUpdater(iconPNG)
	}
	app := mygo.App
	app.SetName("Kimi Glance")

	dataDirOverride := os.Getenv("KIMI_GLANCE_DATA_DIR")
	if dataDirOverride == "" {
		dataDirOverride = os.Getenv("KIMI_PULSE_DATA_DIR")
	}
	if dataDirOverride != "" {
		app.SetPath(mygo.PathUserData, dataDirOverride)
	}

	dataDir, err := app.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	if dataDirOverride == "" {
		_ = migrateLegacyUserData(dataDir)
	}

	var guard *InstanceGuard
	if os.Getenv("MYGO_GENERATE") == "" {
		g, isFirst, err := AcquireInstanceGuard(dataDir)
		if err != nil {
			log.Fatalf("single instance lock: %v", err)
		}
		if !isFirst {
			return
		}
		guard = g
		defer guard.Close()
	}

	monitor := NewMonitor(dataDir, trayPNG)
	mygo.Bind(monitor)
	mygo.Bind(&AndroidService{})

	app.WhenReady(func() {
		syncAutoUpdateSetting(monitor.getSettings().AutoUpdate)
		vibrancy := mygo.VibrancyNone
		if monitor.getSettings().GlassUI {
			vibrancy = mygo.VibrancyHUD
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Kimi Glance",
			Width:           compactWidth,
			Height:          compactHeight,
			MinWidth:        1,
			MinHeight:       1,
			MaxWidth:        expandedWidth,
			MaxHeight:       expandedHeight,
			DisableResize:   true,
			DisableShadow:   true,
			CornerRadius:    12,
			Frameless:       true,
			Transparent:     true,
			Vibrancy:        vibrancy,
			AlwaysOnTop:     effectiveAlwaysOnTop(monitor.getSettings()),
			SkipTaskbar:     true,
			AutoHideMenuBar: true,
			URL:             "/",
		})
		if err := win.SetIcon(iconPNG); err != nil {
			log.Printf("window icon: %v", err)
		}
		win.SetOpacity(float64(monitor.getSettings().Opacity) / 100)

		win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting {
				e.PreventDefault()
				win.Hide()
			}
		})
		win.OnClosed(monitor.stop)

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "kimi-glance-tray",
			Icon:           defaultTrayIconPNG(trayPNG),
			IconIsTemplate: trayIconIsTemplate(),
			ToolTip:        "Kimi Glance",
			Menu:           buildTrayMenu(monitor, win),
		})
		if err != nil {
			log.Printf("system tray: %v", err)
		} else {
			tray.OnClick(monitor.ToggleVisibility)
		}

		if guard != nil {
			guard.SetHandler(func() {
				win.Show()
				win.Focus()
			})
		}
		app.OnWindowAllClosed(func() {})

		monitor.attachWindow(win, tray)
		win.OnReadyToShow(func() { win.Show() })
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func buildTrayMenu(m *Monitor, win *mygo.Window) *mygo.Menu {
	settings := m.getSettings()
	pinItem := &mygo.MenuItem{ID: "always-on-top", Label: "窗口置顶", Type: mygo.MenuItemCheckbox, Checked: settings.AlwaysOnTop, Disabled: settings.DesktopWidget, Click: func(item *mygo.MenuItem, _ *mygo.Window) {
		enabled := item.Checked
		go func() {
			s := m.getSettings()
			s.AlwaysOnTop = enabled
			_, _ = m.SaveSettings(s)
		}()
	}}
	desktopItem := &mygo.MenuItem{ID: "desktop-widget", Label: "桌面组件模式", Type: mygo.MenuItemCheckbox, Checked: settings.DesktopWidget, Hidden: runtime.GOOS != "darwin", Click: func(item *mygo.MenuItem, _ *mygo.Window) {
		enabled := item.Checked
		go func() {
			s := m.getSettings()
			s.DesktopWidget = enabled
			if _, err := m.SaveSettings(s); err != nil {
				item.SetChecked(!enabled)
			}
		}()
	}}
	m.mu.Lock()
	m.pinMenuItem = pinItem
	m.desktopMenuItem = desktopItem
	m.mu.Unlock()
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 / 隐藏", Click: func(*mygo.MenuItem, *mygo.Window) { m.ToggleVisibility() }},
		{Label: "立即刷新", Click: func(*mygo.MenuItem, *mygo.Window) { go m.Refresh() }},
		{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { _ = m.OpenSettings() }},
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { checkForUpdatesNow() }},
		pinItem,
		desktopItem,
		mygo.Separator(),
		{Label: "打开 Kimi Code 控制台", Click: func(*mygo.MenuItem, *mygo.Window) { go func() { _ = m.OpenConsole() }() }},
		{Label: "打开订阅与加量包页面", Click: func(*mygo.MenuItem, *mygo.Window) { go func() { _ = m.OpenSubscription() }() }},
		mygo.Separator(),
		{Label: "退出 Kimi Glance", Click: func(*mygo.MenuItem, *mygo.Window) { m.QuitApp() }},
	})
}
