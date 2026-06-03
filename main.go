package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

	for i, p := range possiblePaths {
		fmt.Printf("%d: %s\n", i, p)
	}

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
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	rez, err := loadAuthConfigFromDir(home)
	if err != nil {
		return
	}
	for k, v := range rez.Config {
		fmt.Printf("Provider: %s\n", k)
		fmt.Printf("  Type: %s\n", v.Type)
		fmt.Printf("  Key: %s\n", v.Key)
		fmt.Printf("  Refresh: %s\n", v.Refresh)
		fmt.Printf("  Expires: %d\n", v.Expires)
		fmt.Printf("  AccountId: %s\n", v.AccountID)
		fmt.Printf("  Expires: %s\n", v.AccountID)
		fmt.Printf("  Access: %s\n", v.Access)
		fmt.Println()
	}
}
