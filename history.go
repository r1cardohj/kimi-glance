package main

import (
	"encoding/json"
	"math"
	"os"
	"time"
)

func loadHistory(path string) []HistoryPoint {
	data, err := os.ReadFile(path)
	if err != nil {
		return []HistoryPoint{}
	}
	var points []HistoryPoint
	if json.Unmarshal(data, &points) != nil || points == nil {
		return []HistoryPoint{}
	}
	return pruneHistory(points, time.Now())
}

func appendHistory(points []HistoryPoint, p HistoryPoint, now time.Time) ([]HistoryPoint, bool) {
	cutoff := now.Add(-30 * 24 * time.Hour).UnixMilli()
	first := 0
	for first < len(points) && points[first].Time < cutoff {
		first++
	}
	points = points[first:]

	changed := true
	if len(points) > 0 {
		last := points[len(points)-1]
		dt := p.Time - last.Time
		if dt < 60_000 && math.Abs(p.RatioMonth-last.RatioMonth) < 0.005 && math.Abs(p.Ratio5h-last.Ratio5h) < 0.01 {
			changed = false
		}
	}
	if !changed {
		return points, false
	}
	points = append(points, p)
	if len(points) > 1500 {
		points = points[len(points)-1500:]
	}
	return points, true
}

func pruneHistory(points []HistoryPoint, now time.Time) []HistoryPoint {
	cutoff := now.Add(-30 * 24 * time.Hour).UnixMilli()
	first := 0
	for first < len(points) && points[first].Time < cutoff {
		first++
	}
	out := append([]HistoryPoint(nil), points[first:]...)
	if out == nil {
		out = []HistoryPoint{}
	}
	return out
}

func saveHistory(path string, points []HistoryPoint) {
	data, err := json.Marshal(points)
	if err != nil {
		return
	}
	_ = writeFileAtomic(path, data, 0o600)
}

func recentHistory(points []HistoryPoint, now time.Time) []HistoryPoint {
	cutoff := now.Add(-7 * 24 * time.Hour).UnixMilli()
	out := []HistoryPoint{}
	for _, p := range points {
		if p.Time >= cutoff {
			out = append(out, p)
		}
	}
	return out
}
