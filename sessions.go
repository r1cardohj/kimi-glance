package main

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type usageRecord struct {
	FileKey     string
	Time        int64
	Model       string
	ProjectKey  string
	Project     string
	ProjectPath string
	SessionDir  string
	InputOther  int64
	Output      int64
	CacheRead   int64
	CacheCreate int64
}

type fileOffset struct {
	offset int64
	size   int64
}

type SessionScanner struct {
	mu      sync.Mutex
	homeDir string
	files   map[string]fileOffset
	records []usageRecord
}

func NewSessionScanner(homeDir string) *SessionScanner {
	return &SessionScanner{homeDir: homeDir, files: make(map[string]fileOffset)}
}

func (s *SessionScanner) setHomeDir(home string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if normalizeWirePath(home) != normalizeWirePath(s.homeDir) {
		s.homeDir = home
		s.files = make(map[string]fileOffset)
		s.records = nil
	}
}

type wireRecordJSON struct {
	Type       string `json:"type"`
	UsageScope string `json:"usageScope"`
	Time       int64  `json:"time"`
	Model      string `json:"model"`
	Usage      *struct {
		InputOther    int64 `json:"inputOther"`
		Output        int64 `json:"output"`
		CacheRead     int64 `json:"inputCacheRead"`
		CacheCreation int64 `json:"inputCacheCreation"`
		InTokens      int64 `json:"input_tokens"`
		OutTokens     int64 `json:"output_tokens"`
		CacheReadSn   int64 `json:"cache_read_input_tokens"`
		CacheCrSn     int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

func normalizeWirePath(p string) string {
	return strings.ToLower(filepath.Clean(filepath.FromSlash(p)))
}

func (s *SessionScanner) loadProjectMap() map[string]string {
	m := make(map[string]string)
	f, err := os.Open(filepath.Join(s.homeDir, "session_index.jsonl"))
	if err != nil {
		return m
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, 64<<20))
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var row struct {
			SessionDir string `json:"sessionDir"`
			WorkDir    string `json:"workDir"`
		}
		if json.Unmarshal(line, &row) != nil || row.SessionDir == "" || row.WorkDir == "" {
			continue
		}
		cleanDir := normalizeWirePath(row.SessionDir)
		m[cleanDir] = row.WorkDir
		// Also key the workspace bucket directory, so newly created sessions
		// not yet in the index still resolve to their project folder.
		m[normalizeWirePath(filepath.Dir(cleanDir))] = row.WorkDir
	}
	return m
}

func projectLabel(workDir, bucket string) (label, path string) {
	if workDir != "" {
		norm := strings.ReplaceAll(workDir, "\\", "/")
		norm = strings.TrimRight(norm, "/")
		if idx := strings.LastIndex(norm, "/"); idx >= 0 && idx+1 < len(norm) {
			return norm[idx+1:], workDir
		}
		return workDir, workDir
	}
	if strings.HasPrefix(bucket, "wd_") {
		rest := strings.TrimPrefix(bucket, "wd_")
		if idx := strings.LastIndex(rest, "_"); idx > 0 {
			return rest[:idx], rest[:idx]
		}
		return rest, rest
	}
	if bucket != "" {
		return bucket, bucket
	}
	return "未知项目", ""
}

func (s *SessionScanner) scan() LocalUsage {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowMs := now.UnixMilli()
	projectMap := s.loadProjectMap()
	sessionsDir := filepath.Join(s.homeDir, "sessions")

	_ = filepath.WalkDir(sessionsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if d.IsDir() || d.Name() != "wire.jsonl" {
			return nil
		}
		key := normalizeWirePath(path)
		info, err := d.Info()
		if err != nil {
			return nil
		}
		st, known := s.files[key]
		if known && st.offset == info.Size() {
			return nil
		}
		offset := st.offset
		if info.Size() < offset {
			// Truncated or replaced file: drop its old records and re-read it.
			offset = 0
			kept := s.records[:0]
			for _, r := range s.records {
				if r.FileKey != key {
					kept = append(kept, r)
				}
			}
			s.records = kept
		}

		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return nil
		}
		chunk, err := io.ReadAll(io.LimitReader(f, info.Size()-offset))
		if err != nil || len(chunk) == 0 {
			return nil
		}
		lastNL := bytes.LastIndexByte(chunk, '\n')
		if lastNL < 0 {
			return nil
		}
		complete := chunk[:lastNL+1]
		s.files[key] = fileOffset{offset: offset + int64(lastNL+1), size: info.Size()}

		sessionDir := sessionDirOf(path)
		bucket := filepath.Base(filepath.Dir(sessionDir))
		workDir := projectMap[normalizeWirePath(sessionDir)]
		if workDir == "" {
			workDir = projectMap[normalizeWirePath(filepath.Dir(sessionDir))]
		}
		projLabel, projPath := projectLabel(workDir, bucket)
		projKey := projPath
		if projKey == "" {
			projKey = projLabel
		}
		sessKey := normalizeWirePath(sessionDir)

		for _, line := range bytes.Split(complete, []byte{'\n'}) {
			if !bytes.Contains(line, []byte(`"usage.record"`)) {
				continue
			}
			var rec wireRecordJSON
			if json.Unmarshal(line, &rec) != nil || rec.Type != "usage.record" || rec.UsageScope != "turn" || rec.Usage == nil {
				continue
			}
			t := rec.Time
			if t < 1e11 && t > 0 {
				t *= 1000
			}
			if t <= 0 || t > nowMs+5*60*1000 {
				continue
			}
			ioOther := rec.Usage.InputOther + rec.Usage.InTokens
			outTok := rec.Usage.Output + rec.Usage.OutTokens
			cacheRead := rec.Usage.CacheRead + rec.Usage.CacheReadSn
			cacheCr := rec.Usage.CacheCreation + rec.Usage.CacheCrSn
			if ioOther+outTok+cacheRead+cacheCr <= 0 {
				continue
			}
			s.records = append(s.records, usageRecord{
				FileKey:     key,
				Time:        t,
				Model:       rec.Model,
				ProjectKey:  projKey,
				Project:     projLabel,
				ProjectPath: projPath,
				SessionDir:  sessKey,
				InputOther:  ioOther,
				Output:      outTok,
				CacheRead:   cacheRead,
				CacheCreate: cacheCr,
			})
		}
		return nil
	})

	return s.aggregateLocked(now, len(s.files))
}

func sessionDirOf(wirePath string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(wirePath)))
}

func (s *SessionScanner) aggregateLocked(now time.Time, fileCount int) LocalUsage {
	out := LocalUsage{
		Models:       []ModelStat{},
		Projects:     []ProjectStat{},
		Daily:        []DayStat{},
		ScannedFiles: fileCount,
		ScannedAt:    now.Format(time.RFC3339),
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dayStart := midnight.UnixMilli()
	weekStart := midnight.AddDate(0, 0, -6).UnixMilli()
	monthStart := midnight.AddDate(0, 0, -29).UnixMilli()
	twoWeekStart := midnight.AddDate(0, 0, -13).UnixMilli()
	activeSince := now.Add(-15 * time.Minute).UnixMilli()
	last24hSince := now.Add(-24 * time.Hour).UnixMilli()

	modelWeek := make(map[string]TokenUsage)
	projectWeek := make(map[string]ProjectStat)
	activeSessions := make(map[string]bool)
	type dayAgg struct{ tokens, cache, reqs int64 }
	var days [14]dayAgg
	dayIndex := make(map[string]int, 14)
	for i := 0; i < 14; i++ {
		dayIndex[now.AddDate(0, 0, -(13-i)).Format("2006-01-02")] = i
	}

	mergeUsage := func(dst *TokenUsage, u TokenUsage) {
		dst.Requests += u.Requests
		dst.InputOther += u.InputOther
		dst.Output += u.Output
		dst.CacheRead += u.CacheRead
		dst.CacheCreation += u.CacheCreation
		dst.TotalTokens += u.TotalTokens
	}

	for _, r := range s.records {
		u := TokenUsage{
			Requests:      1,
			InputOther:    r.InputOther,
			Output:        r.Output,
			CacheRead:     r.CacheRead,
			CacheCreation: r.CacheCreate,
			TotalTokens:   r.InputOther + r.Output + r.CacheRead + r.CacheCreate,
		}
		mergeUsage(&out.All, u)
		if r.Time >= dayStart {
			mergeUsage(&out.Today, u)
		}
		if r.Time >= last24hSince {
			mergeUsage(&out.Last24h, u)
		}
		if r.Time >= weekStart {
			mergeUsage(&out.Week, u)
			model := r.Model
			if model == "" {
				model = "unknown"
			}
			mu := modelWeek[model]
			mergeUsage(&mu, u)
			modelWeek[model] = mu
			ps := projectWeek[r.ProjectKey]
			mergeUsage(&ps.Usage, u)
			ps.Project = r.Project
			ps.Path = r.ProjectPath
			projectWeek[r.ProjectKey] = ps
		}
		if r.Time >= monthStart {
			mergeUsage(&out.Month, u)
		}
		if r.Time >= activeSince {
			activeSessions[r.SessionDir] = true
		}
		if r.Time >= twoWeekStart {
			date := time.UnixMilli(r.Time).In(now.Location()).Format("2006-01-02")
			if idx, ok := dayIndex[date]; ok {
				days[idx].tokens += u.TotalTokens
				days[idx].cache += u.CacheRead
				days[idx].reqs += u.Requests
			}
		}
	}

	for i, d := range days {
		out.Daily = append(out.Daily, DayStat{
			Date:        now.AddDate(0, 0, -(13 - i)).Format("2006-01-02"),
			TotalTokens: d.tokens,
			CacheRead:   d.cache,
			Requests:    d.reqs,
		})
	}

	out.WeekCacheHitRate = cacheHitRate(out.Week)
	out.TodayCacheHitRate = cacheHitRate(out.Today)
	out.Last24hCacheHitRate = cacheHitRate(out.Last24h)
	out.ActiveSessions = len(activeSessions)

	for model, u := range modelWeek {
		out.Models = append(out.Models, ModelStat{Model: model, Usage: u})
	}
	sort.Slice(out.Models, func(i, j int) bool { return out.Models[i].Usage.TotalTokens > out.Models[j].Usage.TotalTokens })
	if len(out.Models) > 6 {
		out.Models = out.Models[:6]
	}

	for _, ps := range projectWeek {
		out.Projects = append(out.Projects, ps)
	}
	sort.Slice(out.Projects, func(i, j int) bool { return out.Projects[i].Usage.TotalTokens > out.Projects[j].Usage.TotalTokens })
	if len(out.Projects) > 5 {
		out.Projects = out.Projects[:5]
	}
	return out
}

func cacheHitRate(u TokenUsage) float64 {
	den := u.InputOther + u.CacheRead + u.CacheCreation
	if den <= 0 {
		return 0
	}
	return float64(u.CacheRead) / float64(den)
}
