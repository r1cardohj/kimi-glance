package main

import (
	"sync"

	"github.com/egoist/mygo"
)

var InteractFocusEvent = mygo.NewEvent[string]("interact-focus")

const (
	interactWinWidth  = 460
	interactWinHeight = 440
)

var interactLifecycleMu sync.Mutex

// OpenInteractDialog opens (or focuses) the standalone approval / question dialog window.
func (m *Monitor) OpenInteractDialog(sessionID string) {
	interactLifecycleMu.Lock()
	defer interactLifecycleMu.Unlock()

	m.mu.RLock()
	existing := m.interactWin
	mainWin := m.win
	m.mu.RUnlock()

	m.mu.Lock()
	m.interactSessionHint = sessionID
	m.mu.Unlock()

	if existing != nil {
		existing.Show()
		existing.Focus()
		if sessionID != "" {
			_ = InteractFocusEvent.Emit(existing, sessionID)
		}
		return
	}

	width, height := interactWinWidth, interactWinHeight
	x, y := 0, 0
	if mainWin != nil {
		b := mainWin.Bounds()
		x = b.X + b.Width/2 - width/2
		y = b.Y
	} else {
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		x = wa.X + (wa.Width-width)/2
		y = wa.Y + (wa.Height-height)/2
	}
	x, y = clampWindowPosition(x, y, width, height)

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Kimi Glance 待处理确认",
		X:               x,
		Y:               y,
		Width:           width,
		Height:          height,
		MinWidth:        1,
		MinHeight:       1,
		MaxWidth:        width,
		MaxHeight:       height,
		DisableResize:   true,
		DisableShadow:   true,
		Frameless:       true,
		Transparent:     true,
		CornerRadius:    12,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#ffffff, #161616)",
		URL:             "/?view=interact",
	})
	_ = win.SetIcon(iconPNG)
	win.OnClosed(func() {
		m.mu.Lock()
		if m.interactWin == win {
			m.interactWin = nil
		}
		m.mu.Unlock()
	})
	win.OnReadyToShow(func() {
		applyGlassVibrancy(win, m.getSettings().GlassUI)
		win.Show()
		win.Focus()
	})

	m.mu.Lock()
	m.interactWin = win
	m.mu.Unlock()
}

// CloseInteractDialog closes the dialog window without touching the pending interaction.
func (m *Monitor) CloseInteractDialog() {
	interactLifecycleMu.Lock()
	defer interactLifecycleMu.Unlock()

	m.mu.Lock()
	win := m.interactWin
	m.interactWin = nil
	m.mu.Unlock()
	if win != nil {
		win.Close()
	}
}

// ConsumeInteractSessionHint returns and clears the initial session ID for the dialog.
func (m *Monitor) ConsumeInteractSessionHint() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.interactSessionHint
	m.interactSessionHint = ""
	return s
}
