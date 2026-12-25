package main

type QuotaWindow struct {
	Present   bool    `json:"present"`
	UsedRatio float64 `json:"usedRatio"`
	Used      int64   `json:"used"`
	Limit     int64   `json:"limit"`
	Remaining int64   `json:"remaining"`
	HasCounts bool    `json:"hasCounts"`
	ResetTime string  `json:"resetTime"`
}

type ExtraUsage struct {
	Present             bool   `json:"present"`
	BalanceCents        int64  `json:"balanceCents"`
	TotalCents          int64  `json:"totalCents"`
	Currency            string `json:"currency"`
	MonthlyUsedCents    int64  `json:"monthlyUsedCents"`
	MonthlyLimitCents   int64  `json:"monthlyLimitCents"`
	MonthlyLimitEnabled bool   `json:"monthlyLimitEnabled"`
	Status              string `json:"status"`
}

type TokenUsage struct {
	Requests      int64 `json:"requests"`
	InputOther    int64 `json:"inputOther"`
	Output        int64 `json:"output"`
	CacheRead     int64 `json:"cacheRead"`
	CacheCreation int64 `json:"cacheCreation"`
	TotalTokens   int64 `json:"totalTokens"`
}

type ModelStat struct {
	Model string     `json:"model"`
	Usage TokenUsage `json:"usage"`
}

type ProjectStat struct {
	Project string     `json:"project"`
	Path    string     `json:"path"`
	Usage   TokenUsage `json:"usage"`
}

type DayStat struct {
	Date        string `json:"date"`
	TotalTokens int64  `json:"totalTokens"`
	CacheRead   int64  `json:"cacheRead"`
	Requests    int64  `json:"requests"`
}

type LocalUsage struct {
	Today               TokenUsage    `json:"today"`
	Week                TokenUsage    `json:"week"`
	Month               TokenUsage    `json:"month"`
	All                 TokenUsage    `json:"all"`
	Last24h             TokenUsage    `json:"last24h"`
	WeekCacheHitRate    float64       `json:"weekCacheHitRate"`
	TodayCacheHitRate   float64       `json:"todayCacheHitRate"`
	Last24hCacheHitRate float64       `json:"last24hCacheHitRate"`
	ActiveSessions      int           `json:"activeSessions"`
	Models              []ModelStat   `json:"models"`
	Projects            []ProjectStat `json:"projects"`
	Daily               []DayStat     `json:"daily"`
	ScannedFiles        int           `json:"scannedFiles"`
	ScannedAt           string        `json:"scannedAt"`
}

type HistoryPoint struct {
	Time       int64   `json:"time"`
	Ratio5h    float64 `json:"ratio5h"`
	RatioMonth float64 `json:"ratioMonth"`
}

type BurnForecast struct {
	Status           string  `json:"status"` // collecting | idle | safe | tight | willExhaust | exhausted | unavailable
	RatePctPerHour   float64 `json:"ratePctPerHour"`
	ProjectedAtReset float64 `json:"projectedAtReset"`
	ExhaustAt        string  `json:"exhaustAt"`
	TimeToExhaustSec int64   `json:"timeToExhaustSec"`
	SampleCount      int     `json:"sampleCount"`
	SampleMinutes    int64   `json:"sampleMinutes"`
}

type QuotaSnapshot struct {
	Forecast       BurnForecast   `json:"forecast"`
	HasData        bool           `json:"hasData"`
	OK             bool           `json:"ok"`
	FetchedAt      string         `json:"fetchedAt"`
	NextPollAt     string         `json:"nextPollAt"`
	Error          string         `json:"error"`
	NeedsLogin     bool           `json:"needsLogin"`
	ProfileError   string         `json:"profileError"`
	PlanName       string         `json:"planName"`
	Nickname       string         `json:"nickname"`
	Region         string         `json:"region"`
	Limit5h        QuotaWindow    `json:"limit5h"`
	Limit7d        QuotaWindow    `json:"limit7d"`
	MonthTotal     QuotaWindow    `json:"monthTotal"`
	MonthCode      QuotaWindow    `json:"monthCode"`
	MonthKimiRatio float64        `json:"monthKimiRatio"`
	Extra          ExtraUsage     `json:"extra"`
	Local          LocalUsage     `json:"local"`
	History        []HistoryPoint `json:"history"`
	Notices        []string       `json:"notices"`
}
