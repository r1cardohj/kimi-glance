package main

import (
	"math"
	"testing"
)

func assertDesktopFree(t *testing.T, x, y int, area desktopRect, obstacles []desktopRect, w, h int) {
	t.Helper()
	r := desktopRect{x, y, w, h}
	if !desktopRectInArea(r, area) {
		t.Fatalf("result %+v is outside work area %+v", r, area)
	}
	if desktopOverlapsAny(r, obstacles, desktopLayoutGap) {
		t.Fatalf("result %+v overlaps an obstacle with gap %d: %+v", r, desktopLayoutGap, obstacles)
	}
}

func TestResolveDesktopPositionAvoidsObstacles(t *testing.T) {
	area := desktopRect{0, 33, 1440, 900}
	obstacles := []desktopRect{
		{8, 41, 180, 180},
		{188, 41, 180, 180},
	}
	x, y := resolveDesktopPosition(60, 70, 316, 128, area, obstacles, 0, desktopLayoutGap)
	assertDesktopFree(t, x, y, area, obstacles, 316, 128)

	desiredDist := math.Hypot(float64(x-60), float64(y-70))
	if desiredDist > 400 {
		t.Fatalf("result (%d,%d) moved too far from desired position: dist=%.1f", x, y, desiredDist)
	}
}

func TestResolveDesktopPositionSnapAndBounds(t *testing.T) {
	area := desktopRect{100, 50, 1000, 700}
	x, y := resolveDesktopPosition(130, 91, 316, 128, area, nil, 8, desktopLayoutGap)
	if x != 132 || y != 90 {
		t.Fatalf("grid snap = (%d,%d), want (132,90)", x, y)
	}

	x, y = resolveDesktopPosition(5000, -500, 316, 128, area, nil, 0, desktopLayoutGap)
	if x != 784 || y != 50 {
		t.Fatalf("clamped position = (%d,%d), want (784,50)", x, y)
	}
}

func TestResolveDesktopPositionCanAlignBesideNativeWidgets(t *testing.T) {
	area := desktopRect{0, 33, 1440, 900}
	obstacles := []desktopRect{{8, 41, 180, 180}}
	x, y := resolveDesktopPosition(100, 90, 316, 128, area, obstacles, 8, desktopLayoutGap)
	assertDesktopFree(t, x, y, area, obstacles, 316, 128)

	leftAligned := x == obstacles[0].X
	rightAligned := x+316 == obstacles[0].X+obstacles[0].Width
	beside := x >= obstacles[0].X+obstacles[0].Width+desktopLayoutGap || x+316 <= obstacles[0].X-desktopLayoutGap
	if !leftAligned && !rightAligned && !beside {
		t.Fatalf("result (%d,%d) is neither aligned nor neatly beside obstacle", x, y)
	}
}

func TestResolveDesktopPositionIsDeterministicAndLeavesObstaclesUnchanged(t *testing.T) {
	area := desktopRect{0, 33, 1440, 900}
	obstacles := []desktopRect{{8, 41, 180, 180}, {188, 41, 180, 180}}
	x1, y1 := resolveDesktopPosition(20, 60, 316, 128, area, obstacles, 8, desktopLayoutGap)
	x2, y2 := resolveDesktopPosition(20, 60, 316, 128, area, obstacles, 8, desktopLayoutGap)
	if x1 != x2 || y1 != y2 {
		t.Fatalf("non-deterministic result: (%d,%d) vs (%d,%d)", x1, y1, x2, y2)
	}
	if obstacles[0] != (desktopRect{8, 41, 180, 180}) || obstacles[1] != (desktopRect{188, 41, 180, 180}) {
		t.Fatalf("obstacle inputs were modified: %+v", obstacles)
	}
}
