package main

import (
	"math"
	"testing"
	"time"
)

func forecastWin(ratio float64, reset time.Time) QuotaWindow {
	return QuotaWindow{Present: true, UsedRatio: ratio, ResetTime: reset.UTC().Format(time.RFC3339)}
}

func TestForecastCollectingOnShortSpan(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	reset := now.Add(3 * time.Hour)
	hist := []HistoryPoint{
		{Time: now.Add(-2 * time.Minute).UnixMilli(), Ratio5h: 0.10},
		{Time: now.UnixMilli(), Ratio5h: 0.12},
	}
	f := computeForecast(hist, forecastWin(0.12, reset), now)
	if f.Status != "collecting" || f.SampleMinutes != 2 {
		t.Fatalf("got %+v, want collecting 2min", f)
	}
}

func TestForecastWillExhaustBeforeReset(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	reset := now.Add(3 * time.Hour) // 还剩 3h，窗口始于 2h 前
	var hist []HistoryPoint
	// 过去 40 分钟内从 0.10 稳定涨到 0.50 -> 斜率约 0.60/h，还需 (1-0.50)/0.60 ≈ 0.83h < 3h
	for i := 0; i <= 20; i++ {
		ts := now.Add(-40 * time.Minute).Add(time.Duration(i*2) * time.Minute)
		r := 0.10 + float64(i)*0.02
		hist = append(hist, HistoryPoint{Time: ts.UnixMilli(), Ratio5h: r})
	}
	f := computeForecast(hist, forecastWin(0.50, reset), now)
	if f.Status != "willExhaust" {
		t.Fatalf("status = %s, want willExhaust (rate=%v proj=%v)", f.Status, f.RatePctPerHour, f.ProjectedAtReset)
	}
	if f.TimeToExhaustSec < 45*60 || f.TimeToExhaustSec > 60*60 {
		t.Fatalf("timeToExhaustSec = %d, want ~50min", f.TimeToExhaustSec)
	}
	if math.Abs(f.RatePctPerHour-60) > 5 {
		t.Fatalf("ratePctPerHour = %v, want ~60", f.RatePctPerHour)
	}
}

func TestForecastSafeAndExcludesOldWindow(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	reset := now.Add(3 * time.Hour)
	// 上一个窗口残留的 95% 旧点（4 小时前，早于窗口起点 now-2h）不应参与计算
	hist := []HistoryPoint{
		{Time: now.Add(-4 * time.Hour).UnixMilli(), Ratio5h: 0.95},
		{Time: now.Add(-3 * time.Hour).UnixMilli(), Ratio5h: 0.95},
	}
	// 当前窗口 30 分钟内从 0.20 到 0.23 -> 斜率 0.06/h，3 小时后预计 0.23+0.18=0.41
	for i := 0; i <= 6; i++ {
		ts := now.Add(-30 * time.Minute).Add(time.Duration(i*5) * time.Minute)
		hist = append(hist, HistoryPoint{Time: ts.UnixMilli(), Ratio5h: 0.20 + float64(i)*0.005})
	}
	f := computeForecast(hist, forecastWin(0.23, reset), now)
	if f.Status != "safe" {
		t.Fatalf("status = %s, want safe", f.Status)
	}
	if f.SampleCount != 7 {
		t.Fatalf("sampleCount = %d, want 7 (old window excluded)", f.SampleCount)
	}
	if math.Abs(f.ProjectedAtReset-0.41) > 0.03 {
		t.Fatalf("projectedAtReset = %v, want ~0.41", f.ProjectedAtReset)
	}
}

func TestForecastIdleAndExhausted(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	reset := now.Add(2 * time.Hour)
	flat := []HistoryPoint{
		{Time: now.Add(-20 * time.Minute).UnixMilli(), Ratio5h: 0.3},
		{Time: now.UnixMilli(), Ratio5h: 0.3},
	}
	f := computeForecast(flat, forecastWin(0.3, reset), now)
	if f.Status != "idle" {
		t.Fatalf("flat status = %s, want idle", f.Status)
	}
	fe := computeForecast(flat, forecastWin(1.0, reset), now)
	if fe.Status != "exhausted" {
		t.Fatalf("full status = %s, want exhausted", fe.Status)
	}
}
