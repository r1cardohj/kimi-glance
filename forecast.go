package main

import (
	"math"
	"time"
)

const (
	forecastWindowDur = 5 * time.Hour
	forecastMinSpanMs = 4 * 60 * 1000
	forecastIdleSlope = 0.002 // 0.2 个百分点/小时以下视为基本无消耗
)

func computeForecast(history []HistoryPoint, w QuotaWindow, now time.Time) BurnForecast {
	out := BurnForecast{Status: "unavailable"}
	nowMs := now.UnixMilli()

	if w.Present && w.UsedRatio >= 0.999 {
		out.Status = "exhausted"
		out.ProjectedAtReset = 1
		out.ExhaustAt = now.UTC().Format(time.RFC3339)
		out.SampleCount = 0
		return out
	}

	if !w.Present {
		return out
	}

	var resetMs int64
	if t, err := time.Parse(time.RFC3339Nano, w.ResetTime); err == nil {
		resetMs = t.UnixMilli()
	}
	windowStart := nowMs - int64(forecastWindowDur/time.Millisecond)
	if resetMs > 0 {
		windowStart = resetMs - int64(forecastWindowDur/time.Millisecond)
	}

	// 收集当前窗口内的点，过滤明显属于窗口重置前或异常尖峰的旧点。
	pts := make([]HistoryPoint, 0, 64)
	for _, p := range history {
		if p.Time < windowStart || p.Time > nowMs+60_000 {
			continue
		}
		if p.Ratio5h > w.UsedRatio+0.03 {
			continue
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		out.Status = "collecting"
		return out
	}

	firstT := float64(pts[0].Time)
	lastT := float64(pts[len(pts)-1].Time)
	spanMs := lastT - firstT
	out.SampleCount = len(pts)
	out.SampleMinutes = int64(math.Round(spanMs / 60000))
	if spanMs < forecastMinSpanMs {
		out.Status = "collecting"
		return out
	}

	// 普通最小二乘：x 为相对小时数，y 为 5 小时额度已用比例。
	var sumX, sumY float64
	for _, p := range pts {
		x := (float64(p.Time) - firstT) / float64(time.Hour/time.Millisecond)
		sumX += x
		sumY += p.Ratio5h
	}
	n := float64(len(pts))
	meanX, meanY := sumX/n, sumY/n
	var num, den float64
	for _, p := range pts {
		x := (float64(p.Time) - firstT) / float64(time.Hour/time.Millisecond)
		num += (x - meanX) * (p.Ratio5h - meanY)
		den += (x - meanX) * (x - meanX)
	}
	slope := 0.0
	if den > 1e-9 {
		slope = num / den
	}
	if slope < 0 {
		slope = 0
	}
	out.RatePctPerHour = slope * 100

	remainingSec := float64(0)
	if resetMs > 0 {
		remainingSec = float64(resetMs-nowMs) / 1000
	}

	if slope <= forecastIdleSlope {
		out.Status = "idle"
		if remainingSec > 0 {
			proj := w.UsedRatio + slope*(remainingSec/3600)
			out.ProjectedAtReset = proj
		}
		return out
	}

	hoursToExhaust := (1 - w.UsedRatio) / slope
	exhaustSec := hoursToExhaust * 3600
	out.TimeToExhaustSec = int64(math.Round(exhaustSec))
	out.ExhaustAt = now.Add(time.Duration(exhaustSec * float64(time.Second))).UTC().Format(time.RFC3339)

	if remainingSec <= 0 {
		out.Status = "unavailable"
		return out
	}

	projAtReset := w.UsedRatio + slope*(remainingSec/3600)
	out.ProjectedAtReset = projAtReset

	if exhaustSec < remainingSec-60 {
		out.Status = "willExhaust"
	} else if projAtReset >= 0.8 || w.UsedRatio >= 0.8 {
		out.Status = "tight"
	} else {
		out.Status = "safe"
	}
	return out
}
