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
	FiveHourPct      *float64 `json:"five_hour_pct"`
	FiveHourResetsAt *float64 `json:"five_hour_resets_at"`
	SevenDayPct      *float64 `json:"seven_day_pct"`
	SevenDayResetsAt *float64 `json:"seven_day_resets_at"`
	Model            string   `json:"model"`
	UpdatedAt        string   `json:"updated_at"`
}

type OpenAI struct{}

func NewOpenAI() *OpenAI { return &OpenAI{} }

func (o *OpenAI) Name() string { return "openai" }

func (o *OpenAI) FetchUsage() ([]byte, error) {
	if rl := loadSQLiteRateLimits(); rl != nil {
		return json.Marshal(rl)
	}
	if rl := loadJSONLRateLimits(); rl != nil {
		return json.Marshal(rl)
	}
	return nil, fmt.Errorf("no codex rate limits found")
}

// --- SQLite ---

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
	const marker = "websocket event: "
	idx := strings.Index(body, marker)
	if idx < 0 {
		return nil
	}
	var event map[string]any
	if err := json.Unmarshal([]byte(body[idx+len(marker):]), &event); err != nil {
		return nil
	}

	updatedAt := time.Unix(int64(ts), 0).UTC().Format(time.RFC3339)
	model := eventValue(body, "model")

	switch event["type"] {
	case "codex.rate_limits":
		rl := asMap(event["rate_limits"])
		return buildLimits(asMap(rl["primary"]), asMap(rl["secondary"]), model, updatedAt)
	case "error":
		headers := asMap(event["headers"])
		now := float64(time.Now().Unix())
		primary := map[string]any{"used_percent": headers["X-Codex-Primary-Used-Percent"]}
		secondary := map[string]any{"used_percent": headers["X-Codex-Secondary-Used-Percent"]}
		if r := asOptFloat(headers["X-Codex-Primary-Reset-At"]); r != nil {
			primary["resets_at"] = *r
		} else if after := asOptFloat(headers["X-Codex-Primary-Reset-After-Seconds"]); after != nil {
			primary["resets_at"] = now + *after
		}
		if r := asOptFloat(headers["X-Codex-Secondary-Reset-At"]); r != nil {
			secondary["resets_at"] = *r
		} else if after := asOptFloat(headers["X-Codex-Secondary-Reset-After-Seconds"]); after != nil {
			secondary["resets_at"] = now + *after
		}
		return buildLimits(primary, secondary, model, updatedAt)
	}
	return nil
}

// --- JSONL ---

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
	type fileEntry struct {
		path  string
		mtime time.Time
	}
	var files []fileEntry

	filepath.Walk(codexSessionsDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Ext(path) == ".jsonl" {
			files = append(files, fileEntry{path, info.ModTime()})
		}
		return nil
	})

	sort.Slice(files, func(i, j int) bool { return files[i].mtime.After(files[j].mtime) })

	limit := 30
	if len(files) < limit {
		limit = len(files)
	}
	result := make([]string, limit)
	for i := range result {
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
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["type"] != "event_msg" {
			continue
		}
		payload := asMap(entry["payload"])
		if payload["type"] != "token_count" {
			continue
		}
		if rl := asMap(payload["rate_limits"]); len(rl) > 0 {
			lastRL = rl
			lastTS, _ = entry["timestamp"].(string)
		}
	}

	if lastRL == nil {
		return nil
	}
	return buildLimits(asMap(lastRL["primary"]), asMap(lastRL["secondary"]), "unknown", lastTS)
}

// --- Helpers ---

func buildLimits(primary, secondary map[string]any, model, updatedAt string) *CodexRateLimits {
	now := float64(time.Now().Unix())
	fivePct := asOptFloat(primary["used_percent"])
	fiveReset := asOptFloat(primary["resets_at"])
	if fiveReset == nil {
		fiveReset = asOptFloat(primary["reset_at"])
	}
	sevenPct := asOptFloat(secondary["used_percent"])
	sevenReset := asOptFloat(secondary["resets_at"])
	if sevenReset == nil {
		sevenReset = asOptFloat(secondary["reset_at"])
	}

	if fiveReset != nil && *fiveReset < now {
		fivePct = nil
		fiveReset = nil
	}
	if sevenReset != nil && *sevenReset < now {
		sevenPct = nil
		sevenReset = nil
	}
	if fivePct == nil && sevenPct == nil {
		return nil
	}
	if model == "" {
		model = "unknown"
	}
	return &CodexRateLimits{
		FiveHourPct:      fivePct,
		FiveHourResetsAt: fiveReset,
		SevenDayPct:      sevenPct,
		SevenDayResetsAt: sevenReset,
		Model:            model,
		UpdatedAt:        updatedAt,
	}
}

func eventValue(body, key string) string {
	re := regexp.MustCompile(`[\s{]` + regexp.QuoteMeta(key) + `=(?:"([^"]*)"|([^\s}]+))`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	if m[1] != "" {
		return m[1]
	}
	return m[2]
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
