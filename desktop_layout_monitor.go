package main

import (
	"time"

	"github.com/egoist/mygo"
)

const (
	desktopLayoutGap         = 12
	desktopLayoutGrid        = 8
	desktopMoveSettleDelay   = 250 * time.Millisecond
	desktopDragQuietInterval = 700 * time.Millisecond
)

func (m *Monitor) scheduleDesktopLayout(delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.layoutTimer != nil {
		m.layoutTimer.Stop()
	}
	m.layoutTimer = time.AfterFunc(delay, func() {
		m.applyDesktopLayout(true)
	})
}

func (m *Monitor) stopDesktopLayoutTimer() {
	m.mu.Lock()
	if m.layoutTimer != nil {
		m.layoutTimer.Stop()
		m.layoutTimer = nil
	}
	m.mu.Unlock()
}

func (m *Monitor) applyDesktopLayout(userTriggered bool) {
	s := m.getSettings()
	if !s.DesktopWidget {
		return
	}
	if !userTriggered {
		m.mu.RLock()
		lastMove := m.lastDesktopMove
		m.mu.RUnlock()
		if time.Since(lastMove) < desktopDragQuietInterval {
			return
		}
	}

	m.mu.RLock()
	w := m.win
	m.mu.RUnlock()
	if w == nil {
		return
	}
	b := w.Bounds()
	current := desktopRect{b.X, b.Y, b.Width, b.Height}

	desiredX, desiredY := current.X, current.Y
	if userTriggered && s.HasPosition {
		desiredX, desiredY = s.PositionX, s.PositionY
	}

	controller, err := m.getDesktopController()
	if err != nil {
		return
	}
	var obstacles []desktopRect
	for _, f := range controller.DesktopWidgetFrames() {
		obstacles = append(obstacles, desktopRect{f.X, f.Y, f.Width, f.Height})
	}
	if !userTriggered && !desktopOverlapsAny(current, obstacles, desktopLayoutGap) {
		return
	}

	gridSize := 0
	if userTriggered && s.DesktopAutoAlign {
		gridSize = desktopLayoutGrid
	}
	area := desktopWorkAreaFor(desiredX, desiredY, current.Width, current.Height)
	x, y := resolveDesktopPosition(desiredX, desiredY, current.Width, current.Height, area, obstacles, gridSize, desktopLayoutGap)
	if x == current.X && y == current.Y {
		return
	}

	m.mu.Lock()
	m.settingBounds = true
	m.mu.Unlock()
	w.SetBounds(mygo.Rectangle{X: x, Y: y, Width: current.Width, Height: current.Height})
	m.mu.Lock()
	m.settingBounds = false
	m.mu.Unlock()
}
