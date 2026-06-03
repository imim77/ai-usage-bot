package main

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTestDir(t *testing.T, path string, content string) string {
	t.Helper()
	dir := t.TempDir()
	fullPath := filepath.Join(dir, path)
	os.MkdirAll(filepath.Dir(fullPath), 0755)
	os.WriteFile(fullPath, []byte(content), 0644)
	return dir
}

func TestLoadAuthConfigFromDir_Success(t *testing.T) {
	authContent := `{"provider1":{"type":"oauth","access":"token123"}}`
	dir := setupTestDir(t, ".local/share/opencode/auth.json", authContent)

	result, err := loadAuthConfigFromDir(dir)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Path != filepath.Join(dir, ".local/share/opencode/auth.json") {
		t.Fatalf("unexpected path: %s", result.Path)
	}
	if result.Config["provider1"].Type != "oauth" {
		t.Fatalf("unexpected type: %s", result.Config["provider1"].Type)
	}
	if result.Config["provider1"].Access != "token123" {
		t.Fatalf("unexpected access: %s", result.Config["provider1"].Access)
	}
}

func TestLoadAuthConfigFromDir_XDGDataHome(t *testing.T) {
	authContent := `{"provider2":{"type":"api-key","key":"secret"}}`
	xdgDir := t.TempDir()
	os.MkdirAll(filepath.Join(xdgDir, "opencode"), 0755)
	os.WriteFile(filepath.Join(xdgDir, "opencode/auth.json"), []byte(authContent), 0644)

	t.Setenv("XDG_DATA_HOME", xdgDir)

	homeDir := t.TempDir()
	result, err := loadAuthConfigFromDir(homeDir)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Config["provider2"].Key != "secret" {
		t.Fatalf("unexpected key: %s", result.Config["provider2"].Key)
	}
}

func TestLoadAuthConfigFromDir_NoFile(t *testing.T) {
	dir := t.TempDir()
	_, err := loadAuthConfigFromDir(dir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestLoadAuthConfigFromDir_InvalidJSON(t *testing.T) {
	dir := setupTestDir(t, ".local/share/opencode/auth.json", "not json")
	_, err := loadAuthConfigFromDir(dir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestLoadAuthConfigFromDir_MultipleFields(t *testing.T) {
	authContent := `{
		"my-provider": {
			"type": "oauth",
			"refresh": "refresh_token",
			"access": "access_token",
			"expires": 1234567890,
			"accountId": "acc_123",
			"key": "api_key"
		}
	}`
	dir := setupTestDir(t, ".local/share/opencode/auth.json", authContent)

	result, err := loadAuthConfigFromDir(dir)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	cfg := result.Config["my-provider"]
	if cfg.Type != "oauth" {
		t.Errorf("unexpected type: %s", cfg.Type)
	}
	if cfg.Refresh != "refresh_token" {
		t.Errorf("unexpected refresh: %s", cfg.Refresh)
	}
	if cfg.Access != "access_token" {
		t.Errorf("unexpected access: %s", cfg.Access)
	}
	if cfg.Expires != 1234567890 {
		t.Errorf("unexpected expires: %d", cfg.Expires)
	}
	if cfg.AccountID != "acc_123" {
		t.Errorf("unexpected accountId: %s", cfg.AccountID)
	}
	if cfg.Key != "api_key" {
		t.Errorf("unexpected key: %s", cfg.Key)
	}
}
