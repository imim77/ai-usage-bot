package main

import (
	"context"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/imim77/ai-usage/internal/logger"
	"github.com/imim77/ai-usage/internal/messenger"
	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()

	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	allowedUserIDStr := os.Getenv("TELEGRAM_ALLOWED_USER_ID")
	workspaceID := os.Getenv("WORKSPACE_ID")
	authCookie := os.Getenv("AUTH_COOKIE")

	if token == "" || allowedUserIDStr == "" || workspaceID == "" || authCookie == "" {
		logger.Fatal().Msg("TELEGRAM_BOT_TOKEN, TELEGRAM_ALLOWED_USER_ID, WORKSPACE_ID, and AUTH_COOKIE must be set")
	}

	allowedUserID, err := strconv.ParseInt(allowedUserIDStr, 10, 64)
	if err != nil {
		logger.Fatal().Err(err).Msg("invalid TELEGRAM_ALLOWED_USER_ID")
	}

	bot, err := messenger.NewTelegramBot(token, allowedUserID, workspaceID, authCookie)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to create telegram bot")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	logger.Info().Msg("bot started")
	bot.Start(ctx)
	logger.Info().Msg("bot stopped")
}
