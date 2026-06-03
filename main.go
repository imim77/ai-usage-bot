package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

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

	fmt.Printf("usage response: %s\n", result)
}
