package main

import (
	"math"
	"sort"

	"github.com/egoist/mygo"
)

type desktopRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

func snapDesktopValue(v, origin, grid int) int {
	if grid <= 0 {
		return v
	}
	return origin + int(math.Round(float64(v-origin)/float64(grid)))*grid
}

func desktopRectsOverlap(a, b desktopRect) bool {
	return a.X < b.X+b.Width && a.X+a.Width > b.X && a.Y < b.Y+b.Height && a.Y+a.Height > b.Y
}

func desktopOverlapsAny(r desktopRect, obstacles []desktopRect, gap int) bool {
	for _, o := range obstacles {
		expanded := desktopRect{X: o.X - gap, Y: o.Y - gap, Width: o.Width + 2*gap, Height: o.Height + 2*gap}
		if desktopRectsOverlap(r, expanded) {
			return true
		}
	}
	return false
}

func desktopRectInArea(r, area desktopRect) bool {
	return r.X >= area.X && r.Y >= area.Y && r.X+r.Width <= area.X+area.Width && r.Y+r.Height <= area.Y+area.Height
}

func clampDesktopRect(r, area desktopRect) desktopRect {
	maxX := area.X + area.Width - r.Width
	maxY := area.Y + area.Height - r.Height
	if maxX < area.X {
		maxX = area.X
	}
	if maxY < area.Y {
		maxY = area.Y
	}
	r.X = minInt(maxX, maxInt(area.X, r.X))
	r.Y = minInt(maxY, maxInt(area.Y, r.Y))
	return r
}

func resolveDesktopPosition(desiredX, desiredY, width, height int, area desktopRect, obstacles []desktopRect, gridSize, gap int) (int, int) {
	desiredX = snapDesktopValue(desiredX, area.X, gridSize)
	desiredY = snapDesktopValue(desiredY, area.Y, gridSize)
	base := clampDesktopRect(desktopRect{X: desiredX, Y: desiredY, Width: width, Height: height}, area)
	desiredX, desiredY = base.X, base.Y

	addAxisValues := func(values []int, origin int, rawValues ...int) []int {
		seen := make(map[int]bool, len(values)+len(rawValues)*2)
		out := append([]int(nil), values...)
		for _, v := range out {
			seen[v] = true
		}
		for _, v := range rawValues {
			for _, candidate := range []int{v, snapDesktopValue(v, origin, gridSize)} {
				if !seen[candidate] {
					seen[candidate] = true
					out = append(out, candidate)
				}
			}
		}
		return out
	}

	maxX := area.X + area.Width - width
	maxY := area.Y + area.Height - height
	xs := addAxisValues(nil, area.X, desiredX, area.X, maxX)
	ys := addAxisValues(nil, area.Y, desiredY, area.Y, maxY)
	for _, o := range obstacles {
		xs = addAxisValues(xs, area.X, o.X-width-gap, o.X+o.Width+gap, o.X, o.X+o.Width-width)
		ys = addAxisValues(ys, area.Y, o.Y-height-gap, o.Y+o.Height+gap, o.Y, o.Y+o.Height-height)
	}
	sort.Ints(xs)
	sort.Ints(ys)

	bestScore := int64(math.MaxInt64)
	bestX, bestY := base.X, base.Y
	found := false
	for _, y := range ys {
		for _, x := range xs {
			r := desktopRect{X: x, Y: y, Width: width, Height: height}
			if !desktopRectInArea(r, area) {
				continue
			}
			if desktopOverlapsAny(r, obstacles, gap) {
				continue
			}
			dx := int64(x - desiredX)
			dy := int64(y - desiredY)
			score := dx*dx + dy*dy
			if score < bestScore {
				bestScore = score
				bestX, bestY = x, y
				found = true
			}
		}
	}
	if found {
		return bestX, bestY
	}
	return base.X, base.Y
}

func desktopWorkAreaFor(x, y, w, h int) desktopRect {
	displays := mygo.Screen.Displays()
	fallback := mygo.Screen.PrimaryDisplay().WorkArea
	best := desktopRect{fallback.X, fallback.Y, fallback.Width, fallback.Height}
	bestScore := int64(-1)
	cx, cy := int64(x+w/2), int64(y+h/2)
	for _, d := range displays {
		wa := d.WorkArea
		ix1, iy1 := maxInt(x, wa.X), maxInt(y, wa.Y)
		ix2, iy2 := minInt(x+w, wa.X+wa.Width), minInt(y+h, wa.Y+wa.Height)
		overlap := int64(maxInt(0, ix2-ix1)) * int64(maxInt(0, iy2-iy1))
		if cx >= int64(wa.X) && cx < int64(wa.X+wa.Width) && cy >= int64(wa.Y) && cy < int64(wa.Y+wa.Height) {
			overlap += 1_000_000_000_000
		}
		if overlap > bestScore {
			bestScore = overlap
			best = desktopRect{wa.X, wa.Y, wa.Width, wa.Height}
		}
	}
	return best
}
