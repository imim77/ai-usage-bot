package providers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var (
	codexSessionsDir = filepath.Join(os.Getenv("HOME"), ".codex", "sessions")
	codexLogsDB      = filepath.Join(os.Getenv("HOME"), ".codex", "logs_2.sqlite")
)

type CodexRateLimits struct {
	FiveHourPct       *float64 `json:"five_hour_pct"`
	FiveHourResetsAt  *float64 `json:"five_hour_resets_at"`
	SevenDayPct       *float64 `json:"seven_day_pct"`
	SevenDayResetsAt  *float64 `json:"seven_day_resets_at"`
	FiveHourWindowMin *float64 `json:"five_hour_window_minutes"`
	SevenDayWindowMin *float64 `json:"seven_day_window_minutes"`
	Model             string   `json:"model"`
	UpdatedAt         string   `json:"updated_at"`
}

type OpenAI struct{}

func NewOpenAI() *OpenAI {
	return &OpenAI{}
}

func (o *OpenAI) Name() string {
	return "openai"
}

func (o *OpenAI) FetchUsage() ([]byte, error) {
	limits := loadRateLimits()
	if limits == nil {
		return nil, fmt.Errorf("no codex rate limits found")
	}
	return json.Marshal(limits)
}

func loadRateLimits() *CodexRateLimits {
	sqliteLimits := loadSQLiteRateLimits()
	jsonlLimits := loadJSONLRateLimits()

	if sqliteLimits == nil {
		return jsonlLimits
	}
	if jsonlLimits == nil {
		return sqliteLimits
	}

	if merged := mergeRateLimits(sqliteLimits, jsonlLimits); merged != nil {
		return merged
	}

	if rateLimitsTimestamp(jsonlLimits).After(rateLimitsTimestamp(sqliteLimits)) {
		return jsonlLimits
	}
	return sqliteLimits
}

func rateLimitsTimestamp(rl *CodexRateLimits) time.Time {
	if rl == nil || rl.UpdatedAt == "" {
		return time.Time{}
	}
	t, err := parseTimestamp(rl.UpdatedAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

func mergeRateLimits(sqlite, jsonl *CodexRateLimits) *CodexRateLimits {
	sqliteTS := rateLimitsTimestamp(sqlite)
	jsonlTS := rateLimitsTimestamp(jsonl)

	fivePct, fiveReset, fiveWindow := pickWindow(
		sqlite.FiveHourPct, sqlite.FiveHourResetsAt, sqlite.FiveHourWindowMin, sqliteTS,
		jsonl.FiveHourPct, jsonl.FiveHourResetsAt, jsonl.FiveHourWindowMin, jsonlTS,
	)
	sevenPct, sevenReset, sevenWindow := pickWindow(
		sqlite.SevenDayPct, sqlite.SevenDayResetsAt, sqlite.SevenDayWindowMin, sqliteTS,
		jsonl.SevenDayPct, jsonl.SevenDayResetsAt, jsonl.SevenDayWindowMin, jsonlTS,
	)

	if fivePct == nil && sevenPct == nil {
		return nil
	}

	newer := sqlite
	if jsonlTS.After(sqliteTS) {
		newer = jsonl
	}

	return &CodexRateLimits{
		FiveHourPct:       fivePct,
		FiveHourResetsAt:  fiveReset,
		SevenDayPct:       sevenPct,
		SevenDayResetsAt:  sevenReset,
		FiveHourWindowMin: fiveWindow,
		SevenDayWindowMin: sevenWindow,
		Model:             newer.Model,
		UpdatedAt:         newer.UpdatedAt,
	}
}

func pickWindow(
	sqlPct, sqlReset, sqlWindow *float64, sqlTS time.Time,
	jsonlPct, jsonlReset, jsonlWindow *float64, jsonlTS time.Time,
) (*float64, *float64, *float64) {
	if sqlPct == nil {
		return jsonlPct, jsonlReset, jsonlWindow
	}
	if jsonlPct == nil {
		return sqlPct, sqlReset, sqlWindow
	}
	if activeWindowLimitReached(sqlPct, sqlReset, jsonlReset) {
		return sqlPct, sqlReset, sqlWindow
	}
	if jsonlTS.After(sqlTS) {
		return jsonlPct, jsonlReset, jsonlWindow
	}
	return sqlPct, sqlReset, sqlWindow
}

func activeWindowLimitReached(pct, sqlReset, jsonlReset *float64) bool {
	if pct == nil || *pct < 100 {
		return false
	}
	if sqlReset == nil {
		return true
	}
	now := float64(time.Now().Unix())
	if *sqlReset < now {
		return false
	}
	return jsonlReset == nil || *jsonlReset <= *sqlReset+60
}

// --- SQLite rate limits ---

func loadSQLiteRateLimits() *CodexRateLimits {
	if _, err := os.Stat(codexLogsDB); err != nil {
		return nil
	}

	db, err := sql.Open("sqlite3", codexLogsDB+"?mode=ro")
	if err != nil {
		return nil
	}
	defer db.Close()

	rows, err := db.Query(
		`SELECT ts, feedback_log_body FROM logs
		 WHERE target = 'codex_api::endpoint::responses_websocket'
		 AND (feedback_log_body LIKE '%websocket event: {"type":"codex.rate_limits"%'
		 OR feedback_log_body LIKE '%websocket event: {"type":"error"%usage_limit_reached%')
		 ORDER BY ts DESC, ts_nanos DESC, id DESC LIMIT 50`,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var ts float64
		var body string
		if err := rows.Scan(&ts, &body); err != nil {
			continue
		}
		if rl := parseSQLiteRow(ts, body); rl != nil {
			return rl
		}
	}
	return nil
}

func parseSQLiteRow(ts float64, body string) *CodexRateLimits {
	event := websocketEventPayload(body)
	if event == nil {
		return nil
	}
	typ, _ := event["type"].(string)
	switch typ {
	case "codex.rate_limits":
		return rateLimitsFromEvent(event, body, ts)
	case "error":
		return rateLimitsFromError(event, body, ts)
	}
	return nil
}

func websocketEventPayload(body string) map[string]any {
	const marker = "websocket event: "
	idx := strings.Index(body, marker)
	if idx < 0 {
		return nil
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(body[idx+len(marker):]), &data); err != nil {
		return nil
	}
	return data
}

func rateLimitsFromEvent(event map[string]any, body string, ts float64) *CodexRateLimits {
	rl := asMap(event["rate_limits"])
	primary := asMap(rl["primary"])
	secondary := asMap(rl["secondary"])

	return buildRateLimits(
		asOptFloat(primary["used_percent"]),
		asOptFloat(primary["reset_at"]),
		asOptFloat(primary["window_minutes"]),
		asOptFloat(secondary["used_percent"]),
		asOptFloat(secondary["reset_at"]),
		asOptFloat(secondary["window_minutes"]),
		eventValue(body, "model"),
		timestampFromLogTS(ts),
	)
}

func rateLimitsFromError(event map[string]any, body string, ts float64) *CodexRateLimits {
	headers := asMap(event["headers"])
	now := float64(time.Now().Unix())

	primaryReset := asOptFloat(headers["X-Codex-Primary-Reset-At"])
	if primaryReset == nil {
		if after := asOptFloat(headers["X-Codex-Primary-Reset-After-Seconds"]); after != nil {
			v := now + *after
			primaryReset = &v
		}
	}

	secondaryReset := asOptFloat(headers["X-Codex-Secondary-Reset-At"])
	if secondaryReset == nil {
		if after := asOptFloat(headers["X-Codex-Secondary-Reset-After-Seconds"]); after != nil {
			v := now + *after
			secondaryReset = &v
		}
	}

	return buildRateLimits(
		asOptFloat(headers["X-Codex-Primary-Used-Percent"]),
		primaryReset, nil,
		asOptFloat(headers["X-Codex-Secondary-Used-Percent"]),
		secondaryReset, nil,
		eventValue(body, "model"),
		timestampFromLogTS(ts),
	)
}

func buildRateLimits(
	primaryPct, primaryReset, primaryWindow *float64,
	secondaryPct, secondaryReset, secondaryWindow *float64,
	model string, updatedAt string,
) *CodexRateLimits {
	now := float64(time.Now().Unix())
	if primaryReset != nil && *primaryReset < now {
		primaryPct = nil
		primaryReset = nil
	}
	if secondaryReset != nil && *secondaryReset < now {
		secondaryPct = nil
		secondaryReset = nil
	}
	if primaryPct == nil && secondaryPct == nil {
		return nil
	}
	if model == "" {
		model = "unknown"
	}
	return &CodexRateLimits{
		FiveHourPct:       primaryPct,
		FiveHourResetsAt:  primaryReset,
		SevenDayPct:       secondaryPct,
		SevenDayResetsAt:  secondaryReset,
		FiveHourWindowMin: primaryWindow,
		SevenDayWindowMin: secondaryWindow,
		Model:             model,
		UpdatedAt:         updatedAt,
	}
}

// --- JSONL rate limits ---

const recentJSONLScanLimit = 30

func loadJSONLRateLimits() *CodexRateLimits {
	if _, err := os.Stat(codexSessionsDir); err != nil {
		return nil
	}

	for _, path := range recentJSONLFiles() {
		if rl := extractRateLimits(path); rl != nil {
			return rl
		}
	}
	return nil
}

func recentJSONLFiles() []string {
	var files []struct {
		path  string
		mtime time.Time
	}

	err := filepath.Walk(codexSessionsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".jsonl" {
			files = append(files, struct {
				path  string
				mtime time.Time
			}{path, info.ModTime()})
		}
		return nil
	})
	if err != nil {
		return nil
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].mtime.After(files[j].mtime)
	})

	limit := recentJSONLScanLimit
	if len(files) < limit {
		limit = len(files)
	}
	result := make([]string, limit)
	for i := 0; i < limit; i++ {
		result[i] = files[i].path
	}
	return result
}

func extractRateLimits(path string) *CodexRateLimits {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var lastRL map[string]any
	var lastTS string

	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry["type"] != "event_msg" {
			continue
		}
		payload := asMap(entry["payload"])
		if payload["type"] != "token_count" {
			continue
		}
		rl := asMap(payload["rate_limits"])
		if len(rl) > 0 {
			lastRL = rl
			lastTS, _ = entry["timestamp"].(string)
		}
	}

	if lastRL == nil {
		return nil
	}

	primary := asMap(lastRL["primary"])
	secondary := asMap(lastRL["secondary"])

	now := float64(time.Now().Unix())
	fivePct := asOptFloat(primary["used_percent"])
	fiveReset := asOptFloat(primary["resets_at"])
	fiveWindow := asOptFloat(primary["window_minutes"])
	sevenPct := asOptFloat(secondary["used_percent"])
	sevenReset := asOptFloat(secondary["resets_at"])
	sevenWindow := asOptFloat(secondary["window_minutes"])

	if fiveReset != nil && *fiveReset < now {
		zero := 0.0
		fivePct = &zero
		fiveReset = nil
	}
	if sevenReset != nil && *sevenReset < now {
		zero := 0.0
		sevenPct = &zero
		sevenReset = nil
	}
	if fivePct == nil && sevenPct == nil {
		return nil
	}

	return &CodexRateLimits{
		FiveHourPct:       fivePct,
		FiveHourResetsAt:  fiveReset,
		SevenDayPct:       sevenPct,
		SevenDayResetsAt:  sevenReset,
		FiveHourWindowMin: fiveWindow,
		SevenDayWindowMin: sevenWindow,
		Model:             "unknown",
		UpdatedAt:         lastTS,
	}
}

// --- Helpers ---

var eventValueRE = regexp.MustCompile(`(?:^|[\s{])(\w[\w.]*)=(?:"([^"]*)"|([^\s}]+))`)

func eventValue(body, key string) string {
	pattern := regexp.MustCompile(`(?:^|[\s{])` + regexp.QuoteMeta(key) + `=(?:"([^"]*)"|([^\s}]+))`)
	m := pattern.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	if m[1] != "" {
		return m[1]
	}
	return m[2]
}

func timestampFromLogTS(ts float64) string {
	if math.IsInf(ts, 0) || math.IsNaN(ts) {
		return ""
	}
	return time.Unix(int64(ts), 0).UTC().Format(time.RFC3339)
}

func parseTimestamp(s string) (time.Time, error) {
	s = strings.Replace(s, "Z", "+00:00", 1)
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999-07:00",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unparseable timestamp: %s", s)
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asOptFloat(v any) *float64 {
	switch val := v.(type) {
	case float64:
		if math.IsInf(val, 0) || math.IsNaN(val) {
			return nil
		}
		return &val
	case json.Number:
		f, err := val.Float64()
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil
		}
		return &f
	}
	return nil
}
