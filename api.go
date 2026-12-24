package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const fixedPointCents = 1e6

type usagePayloadResult struct {
	Limit5h        QuotaWindow
	Limit7d        QuotaWindow
	MonthTotal     QuotaWindow
	MonthCode      QuotaWindow
	MonthKimiRatio float64
	Extra          ExtraUsage
}

type apiStatusError struct {
	Status  int
	Message string
}

func (e *apiStatusError) Error() string { return e.Message }

func numberAsInt64(v any) int64 {
	f, ok := flexFloat(v)
	if !ok {
		return 0
	}
	return int64(math.Trunc(f))
}

func flexFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func ratioValue(v any) (float64, bool) {
	f, ok := flexFloat(v)
	if !ok {
		return 0, false
	}
	if f < 0 {
		f = 0
	}
	return f, true
}

func parseQuotaEntry(v any) QuotaWindow {
	m, ok := v.(map[string]any)
	if !ok {
		return QuotaWindow{}
	}
	ratio, ok := ratioValue(m["used_ratio"])
	if !ok {
		return QuotaWindow{}
	}
	reset, _ := m["reset_time"].(string)
	if reset == "" {
		reset, _ = m["resetTime"].(string)
	}
	return QuotaWindow{Present: true, UsedRatio: ratio, ResetTime: reset}
}

func windowSeconds(w map[string]any) int64 {
	d := numberAsInt64(w["duration"])
	unit, _ := w["timeUnit"].(string)
	switch strings.ToUpper(unit) {
	case "TIME_UNIT_MINUTE", "MINUTE", "MINUTES":
		return d * 60
	case "TIME_UNIT_HOUR", "HOUR", "HOURS":
		return d * 3600
	case "TIME_UNIT_SECOND", "SECOND", "SECONDS":
		return d
	case "TIME_UNIT_DAY", "DAY", "DAYS":
		return d * 86400
	default:
		if d <= 1000 {
			return d * 60
		}
		return d
	}
}

func parseLimitsWindow(v any, targetSeconds int64) QuotaWindow {
	arr, ok := v.([]any)
	if !ok {
		return QuotaWindow{}
	}
	var best QuotaWindow
	bestDiff := int64(math.MaxInt64)
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		w, _ := m["window"].(map[string]any)
		secs := windowSeconds(w)
		diff := secs - targetSeconds
		if diff < 0 {
			diff = -diff
		}
		if secs == 0 || diff > targetSeconds/10 || diff >= bestDiff {
			continue
		}
		detail, _ := m["detail"].(map[string]any)
		if detail == nil {
			continue
		}
		limit := numberAsInt64(detail["limit"])
		used := numberAsInt64(detail["used"])
		remaining := numberAsInt64(detail["remaining"])
		var ratio float64
		hasCounts := limit > 0
		if hasCounts {
			if _, okUsed := flexFloat(detail["used"]); !okUsed && limit > remaining {
				used = limit - remaining
			}
			ratio = float64(used) / float64(limit)
		}
		reset, _ := detail["resetTime"].(string)
		if reset == "" {
			reset, _ = detail["reset_time"].(string)
		}
		if !hasCounts {
			if r, okR := ratioValue(detail["used_ratio"]); okR {
				ratio = r
			} else {
				continue
			}
		}
		best = QuotaWindow{
			Present:   true,
			UsedRatio: ratio,
			Used:      used,
			Limit:     limit,
			Remaining: remaining,
			HasCounts: hasCounts,
			ResetTime: reset,
		}
		bestDiff = diff
	}
	return best
}

func fixedPointToCents(v any) int64 {
	f, ok := flexFloat(v)
	if !ok {
		return 0
	}
	cents := f / fixedPointCents
	if cents > 0 && cents < 1 {
		return 1
	}
	return int64(math.Round(cents))
}

func parseMoney(v any) (int64, string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return 0, "", false
	}
	c, okC := flexFloat(m["priceInCents"])
	if !okC {
		return 0, "", false
	}
	cur, _ := m["currency"].(string)
	return int64(math.Round(c)), cur, true
}

func parseExtraUsage(payload map[string]any, defaultCurrency string) ExtraUsage {
	raw, ok := payload["booster_wallet"].(map[string]any)
	if !ok {
		raw, ok = payload["boosterWallet"].(map[string]any)
	}
	if !ok {
		return ExtraUsage{}
	}
	balance, _ := raw["balance"].(map[string]any)
	if balance == nil {
		return ExtraUsage{}
	}
	if typ, _ := balance["type"].(string); typ != "" && typ != "BOOSTER" {
		return ExtraUsage{}
	}
	totalCents := fixedPointToCents(balance["amount"])
	var balanceCents int64
	if _, okLeft := flexFloat(balance["amountLeft"]); okLeft {
		balanceCents = fixedPointToCents(balance["amountLeft"])
	} else if leftCents, _, okMoney := parseMoney(raw["combinedMoneyLeft"]); okMoney {
		balanceCents = leftCents
	}

	limitCents, limitCur, _ := parseMoney(raw["monthlyChargeLimit"])
	usedCents, usedCur, _ := parseMoney(raw["monthlyUsed"])
	currency := limitCur
	if currency == "" {
		currency = usedCur
	}
	if currency == "" {
		if _, c, okM := parseMoney(raw["combinedMoneyLeft"]); okM {
			currency = c
		}
	}
	if currency == "" {
		currency = defaultCurrency
	}

	limitEnabled := limitCents > 0
	if flag, exists := raw["monthlyChargeLimitEnabled"]; exists {
		if b, okB := flag.(bool); okB {
			limitEnabled = b && limitCents > 0
		}
	}
	status, _ := raw["status"].(string)
	return ExtraUsage{
		Present:             true,
		BalanceCents:        balanceCents,
		TotalCents:          totalCents,
		Currency:            currency,
		MonthlyUsedCents:    usedCents,
		MonthlyLimitCents:   limitCents,
		MonthlyLimitEnabled: limitEnabled,
		Status:              status,
	}
}

func parseUsagePayload(data []byte, region string) (usagePayloadResult, error) {
	var out usagePayloadResult
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return out, fmt.Errorf("额度接口返回了无法解析的数据: %w", err)
	}
	if usages, ok := payload["usages"].(map[string]any); ok {
		out.Limit5h = parseQuotaEntry(usages["limit_5h"])
		out.Limit7d = parseQuotaEntry(usages["limit_7d"])
		out.MonthTotal = parseQuotaEntry(usages["limit_month_total"])
		out.MonthCode = parseQuotaEntry(usages["limit_month_code"])
	}

	// Prefer concrete 5h counts from limits[] when present: some accounts return
	// limit_5h.used_ratio = 0 while limits[] carries the real 5h usage.
	limits5h := parseLimitsWindow(payload["limits"], 5*3600)
	if limits5h.Present {
		if limits5h.ResetTime == "" {
			limits5h.ResetTime = out.Limit5h.ResetTime
		}
		if !out.Limit5h.Present || limits5h.HasCounts {
			out.Limit5h = limits5h
		}
	}
	limits7d := parseLimitsWindow(payload["limits"], 7*86400)
	if limits7d.Present && !out.Limit7d.Present {
		out.Limit7d = limits7d
	}

	if out.MonthTotal.Present {
		code := 0.0
		if out.MonthCode.Present {
			code = out.MonthCode.UsedRatio
		}
		kimi := out.MonthTotal.UsedRatio - code
		if kimi < 0 {
			kimi = 0
		}
		out.MonthKimiRatio = kimi
	}

	defaultCurrency := "USD"
	if region != "global" {
		defaultCurrency = "CNY"
	}
	out.Extra = parseExtraUsage(payload, defaultCurrency)

	if !out.Limit5h.Present && !out.MonthTotal.Present && !out.Limit7d.Present {
		return out, errors.New("接口响应中没有可用的额度窗口数据")
	}
	return out, nil
}

func doJSONGet(ctx context.Context, client *http.Client, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := fmt.Sprintf("额度接口请求失败 (HTTP %d)", resp.StatusCode)
		var e map[string]any
		if json.Unmarshal(body, &e) == nil {
			if m, ok := e["message"].(string); ok && m != "" {
				msg += ": " + m
			} else if m, ok := e["error"].(string); ok && m != "" {
				msg += ": " + m
			} else if em, ok := e["error"].(map[string]any); ok {
				if m, ok := em["message"].(string); ok && m != "" {
					msg += ": " + m
				}
			}
		}
		if resp.StatusCode == http.StatusUnauthorized {
			msg = "登录态已过期或无效 (HTTP 401)"
		}
		return nil, &apiStatusError{Status: resp.StatusCode, Message: msg}
	}
	return body, nil
}

func fetchUsages(ctx context.Context, client *http.Client, baseURL, token string) ([]byte, error) {
	return doJSONGet(ctx, client, strings.TrimRight(baseURL, "/")+"/usages", token)
}

func fetchProfile(ctx context.Context, client *http.Client, baseURL, token string) (planName, nickname string, err error) {
	data, err := doJSONGet(ctx, client, strings.TrimRight(baseURL, "/")+"/me", token)
	if err != nil {
		return "", "", err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return "", "", err
	}
	planName, _ = m["user_level_name"].(string)
	nickname, _ = m["nickname"].(string)
	return strings.TrimSpace(planName), strings.TrimSpace(nickname), nil
}

func formatRFC3339OrRaw(s string) string {
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return s
}
