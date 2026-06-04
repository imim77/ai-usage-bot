package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/imim77/ai-usage/internal"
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
		fmt.Println("WORKSPACE_ID and AUTH_COOKIE must be set in .env file")
		return
	}

	opencodeProvider := providers.NewOpencodeGo(workspaceId, authCookie)

	result, err := opencodeProvider.FetchUsage()
	if err != nil {
		fmt.Printf("error fetching usage: %s\n", err)
		return
	}
	billing, err := internal.ExtractBillingData(string(result))
	if err != nil {
		fmt.Printf("error extracting billing: %s\n", err)
		return
	}
	fmt.Printf("balance: $%.2f\n", billing.Balance)
	if billing.MonthlyLimit != nil {
		fmt.Printf("monthly limit: $%d\n", *billing.MonthlyLimit)
	} else {
		fmt.Printf("monthly limit: not set\n")
	}
	if billing.MonthlyUsage != nil {
		fmt.Printf("monthly usage: $%d\n", *billing.MonthlyUsage)
	} else {
		fmt.Printf("monthly usage: not set\n")
	}
	fmt.Printf("payment method: ****%s\n", billing.PaymentMethodLast4)

	if billing.RollingUsage != nil {
		fmt.Printf("rolling usage (5h): %.1f%% (resets in %s)\n", billing.RollingUsage.UsagePercent, formatDuration(billing.RollingUsage.ResetInSec))
	} else {
		fmt.Printf("rolling usage (5h): not available\n")
	}
	if billing.WeeklyUsage != nil {
		fmt.Printf("weekly usage: %.1f%% (resets in %s)\n", billing.WeeklyUsage.UsagePercent, formatDuration(billing.WeeklyUsage.ResetInSec))
	} else {
		fmt.Printf("weekly usage: not available\n")
	}
	if billing.MonthlyUsageWindow != nil {
		fmt.Printf("monthly usage: %.1f%% (resets in %s)\n", billing.MonthlyUsageWindow.UsagePercent, formatDuration(billing.MonthlyUsageWindow.ResetInSec))
	} else {
		fmt.Printf("monthly usage: not available\n")
	}
}
