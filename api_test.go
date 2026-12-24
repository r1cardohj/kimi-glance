package main

import (
	"math"
	"testing"
)

func TestParseUsagePayloadLiveShape(t *testing.T) {
	body := []byte(`{
  "usage": {"limit": "100", "remaining": "100", "resetTime": "2026-12-28T05:27:58.927739Z"},
  "limits": [
    {"window": {"duration": 300, "timeUnit": "TIME_UNIT_MINUTE"},
     "detail": {"limit": "100", "used": "5", "remaining": "95", "resetTime": "2026-12-24T05:27:58.927739Z"}}
  ],
  "booster_wallet": {
    "status": "STATUS_ACTIVE",
    "balance": {"type": "BOOSTER", "amount": "7500000000", "unit": "UNIT_CURRENCY"},
    "monthlyChargeLimit": {"currency": "CNY", "priceInCents": "10000"},
    "monthlyUsed": {"currency": "CNY", "priceInCents": "250"},
    "combinedMoneyLeft": {"currency": "CNY", "priceInCents": "6250"},
    "combinedMoneyTotal": {"currency": "CNY", "priceInCents": "7500"}
  },
  "usages": {
    "limit_5h": {"used_ratio": 0, "reset_time": "2026-12-24T05:27:59Z"},
    "limit_month_total": {"used_ratio": 0.0999, "reset_time": "2027-01-18T05:27:58Z"},
    "limit_month_code": {"used_ratio": 0.07, "reset_time": "2027-01-18T05:27:58Z"}
  }
}`)

	got, err := parseUsagePayload(body, "mainland-cn")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Limit5h.Present || got.Limit5h.UsedRatio != 0.05 || !got.Limit5h.HasCounts || got.Limit5h.Used != 5 {
		t.Fatalf("limit5h = %+v, want ratio 0.05 from limits[]", got.Limit5h)
	}
	if got.Limit5h.ResetTime != "2026-12-24T05:27:58.927739Z" {
		t.Errorf("reset time = %q", got.Limit5h.ResetTime)
	}
	// Weekly quota was removed; legacy usage.limit=100 must not become a weekly bar.
	if got.Limit7d.Present {
		t.Errorf("unexpected 7d window: %+v", got.Limit7d)
	}
	if !got.MonthTotal.Present || math.Abs(got.MonthTotal.UsedRatio-0.0999) > 1e-9 {
		t.Errorf("month total = %+v", got.MonthTotal)
	}
	if math.Abs(got.MonthKimiRatio-0.0299) > 1e-9 {
		t.Errorf("kimi ratio = %v, want 0.0299", got.MonthKimiRatio)
	}
	if !got.Extra.Present || got.Extra.BalanceCents != 6250 || got.Extra.TotalCents != 7500 {
		t.Errorf("extra = %+v", got.Extra)
	}
	if !got.Extra.MonthlyLimitEnabled || got.Extra.MonthlyLimitCents != 10000 || got.Extra.MonthlyUsedCents != 250 || got.Extra.Currency != "CNY" {
		t.Errorf("extra monthly = %+v", got.Extra)
	}
}

func TestParseUsagePayloadCamelWalletAndAmountLeft(t *testing.T) {
	body := []byte(`{
  "usages": {
    "limit_5h": {"used_ratio": "0.42", "reset_time": "2026-12-24T08:00:00Z"},
    "limit_7d": {"used_ratio": 0.25, "reset_time": "2026-12-31T08:00:00Z"},
    "limit_month_total": {"used_ratio": 0.8},
    "limit_month_code": {"used_ratio": 0.9}
  },
  "boosterWallet": {
    "status": "STATUS_ACTIVE",
    "balance": {"type": "BOOSTER", "amount": "10000000000", "amountLeft": "1234567000"},
    "monthlyChargeLimitEnabled": false,
    "monthlyChargeLimit": {"currency": "USD", "priceInCents": "2000"},
    "monthlyUsed": {"currency": "USD", "priceInCents": "123"}
  }
}`)
	got, err := parseUsagePayload(body, "global")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Limit5h.UsedRatio-0.42) > 1e-9 {
		t.Errorf("limit5h ratio = %v, want 0.42 (no limits[] override)", got.Limit5h.UsedRatio)
	}
	if !got.Limit7d.Present || got.Limit7d.UsedRatio != 0.25 {
		t.Errorf("limit7d = %+v", got.Limit7d)
	}
	if got.Extra.BalanceCents != 1235 || got.Extra.TotalCents != 10000 || got.Extra.MonthlyLimitEnabled || got.Extra.Currency != "USD" {
		t.Errorf("extra = %+v", got.Extra)
	}
	if got.MonthKimiRatio < 0 {
		t.Errorf("kimi ratio should clamp to >=0: %v", got.MonthKimiRatio)
	}
}
