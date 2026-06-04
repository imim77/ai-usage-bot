package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/imim77/ai-usage/internal"
	"github.com/imim77/ai-usage/internal/logger"
	"github.com/imim77/ai-usage/internal/providers"
	"github.com/joho/godotenv"
)

type AuthConfig map[string]ProviderConfig

type ProviderConfig struct {
	Type      string `json:"type"`
	Refresh   string `json:"refresh,omitempty"`
	Access    string `json:"access,omitempty"`
	Expires   int64  `json:"expires,omitempty"`
	AccountID string `json:"accountId,omitempty"`
	Key       string `json:"key,omitempty"`
}

type AuthConfigResult struct {
	Config AuthConfig
	Path   string
}

func loadAuthConfigFromDir(dir string) (AuthConfigResult, error) {
	possiblePaths := []string{}

	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		possiblePaths = append(possiblePaths, filepath.Join(xdg, "opencode/auth.json"))
	}

	possiblePaths = append(possiblePaths,
		filepath.Join(dir, ".local/share/opencode/auth.json"),
		filepath.Join(dir, "Library/Application Support/opencode/auth.json"),
	)

	for _, configPath := range possiblePaths {
		data, err := os.ReadFile(configPath)
		if err != nil {
			continue
		}
		var config AuthConfig
		if err := json.Unmarshal(data, &config); err != nil {
			continue
		}

		return AuthConfigResult{
			Config: config,
			Path:   configPath,
		}, nil
	}
	return AuthConfigResult{}, errors.New("could not find auth.json in any standard location")
}

func formatDuration(seconds int) string {
	d := time.Duration(seconds) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 24 {
		days := h / 24
		remainH := h % 24
		return fmt.Sprintf("%d days %d hours", days, remainH)
	}
	return fmt.Sprintf("%d hours %d minutes", h, m)
}

func main() {
	godotenv.Load()

	workspaceId := os.Getenv("WORKSPACE_ID")
	authCookie := os.Getenv("AUTH_COOKIE")

	if workspaceId == "" || authCookie == "" {
		logger.Fatal().Msg("WORKSPACE_ID and AUTH_COOKIE must be set in .env file")
	}

	opencodeProvider := providers.NewOpencodeGo(workspaceId, authCookie)

	result, err := opencodeProvider.FetchUsage()
	if err != nil {
		logger.Fatal().Err(err).Msg("error fetching usage")
	}

	html := string(result)

	pageData, err := internal.ExtractPageData(html)
	if err != nil {
		logger.Fatal().Err(err).Msg("error extracting page data")
	}

	if pageData.RollingUsage != nil {
		logger.Info().Msgf("rolling usage (5h): %.1f%% (resets in %s)", pageData.RollingUsage.UsagePercent, formatDuration(pageData.RollingUsage.ResetInSec))
	} else {
		logger.Info().Msg("rolling usage (5h): not available")
	}
	if pageData.WeeklyUsage != nil {
		logger.Info().Msgf("weekly usage: %.1f%% (resets in %s)", pageData.WeeklyUsage.UsagePercent, formatDuration(pageData.WeeklyUsage.ResetInSec))
	} else {
		logger.Info().Msg("weekly usage: not available")
	}
	if pageData.MonthlyUsageWindow != nil {
		logger.Info().Msgf("monthly usage: %.1f%% (resets in %s)", pageData.MonthlyUsageWindow.UsagePercent, formatDuration(pageData.MonthlyUsageWindow.ResetInSec))
	} else {
		logger.Info().Msg("monthly usage: not available")
	}
}
