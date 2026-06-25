package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/imim77/ai-usage/internal"
	"github.com/imim77/ai-usage/internal/logger"
	"github.com/imim77/ai-usage/internal/providers"
)

type TelegramBot struct {
	bot           *bot.Bot
	allowedUserID int64
	workspaceID   string
	authCookie    string
}

func NewTelegramBot(token string, allowedUserID int64, workspaceID, authCookie string) (*TelegramBot, error) {
	t := &TelegramBot{
		allowedUserID: allowedUserID,
		workspaceID:   workspaceID,
		authCookie:    authCookie,
	}

	b, err := bot.New(token, bot.WithDefaultHandler(t.handleUsage))
	if err != nil {
		return nil, err
	}
	t.bot = b
	return t, nil
}

func (t *TelegramBot) Start(ctx context.Context) {
	t.bot.Start(ctx)
}

func (t *TelegramBot) handleUsage(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.Message == nil || update.Message.From == nil {
		return
	}
	if update.Message.From.ID != t.allowedUserID {
		return
	}

	text := update.Message.Text
	if !strings.HasPrefix(text, "/usage") {
		return
	}

	parts := strings.Fields(text)
	if len(parts) < 2 {
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Usage: /usage <provider>\nAvailable: opencode-go, openai",
		})
		return
	}

	var p internal.Provider
	switch parts[1] {
	case "opencode-go":
		p = providers.NewOpencodeGo(t.workspaceID, t.authCookie)
	case "openai":
		p = providers.NewOpenAI()
	default:
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Unknown provider. Available: opencode-go, openai",
		})
		return
	}

	result, err := p.FetchUsage()
	if err != nil {
		logger.Error().Err(err).Msg("error fetching usage")
		b.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Error fetching usage data.",
		})
		return
	}

	var msg string
	switch parts[1] {
	case "opencode-go":
		pageData, err := internal.ExtractPageData(string(result))
		if err != nil {
			logger.Error().Err(err).Msg("error extracting page data")
			b.SendMessage(ctx, &bot.SendMessageParams{
				ChatID: update.Message.Chat.ID,
				Text:   "Error parsing usage data.",
			})
			return
		}
		msg = formatOpencodeMessage(pageData)
	case "openai":
		msg = formatOpenAIMessage(result)
	}

	b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   msg,
	})
}

func formatOpencodeMessage(pd *internal.PageData) string {
	var sb strings.Builder
	sb.WriteString("📊 Usage Report (opencode-go)\n\n")

	if pd.RollingUsage != nil {
		fmt.Fprintf(&sb, "⏱ Rolling (5h): %.1f%% (resets in %s)\n", pd.RollingUsage.UsagePercent, internal.FormatDuration(pd.RollingUsage.ResetInSec))
	} else {
		sb.WriteString("⏱ Rolling (5h): not available\n")
	}
	if pd.WeeklyUsage != nil {
		fmt.Fprintf(&sb, "📅 Weekly: %.1f%% (resets in %s)\n", pd.WeeklyUsage.UsagePercent, internal.FormatDuration(pd.WeeklyUsage.ResetInSec))
	} else {
		sb.WriteString("📅 Weekly: not available\n")
	}
	if pd.MonthlyUsageWindow != nil {
		fmt.Fprintf(&sb, "🗓 Monthly: %.1f%% (resets in %s)\n", pd.MonthlyUsageWindow.UsagePercent, internal.FormatDuration(pd.MonthlyUsageWindow.ResetInSec))
	} else {
		sb.WriteString("🗓 Monthly: not available\n")
	}
	return sb.String()
}

func formatOpenAIMessage(data []byte) string {
	var rl providers.CodexRateLimits
	if err := json.Unmarshal(data, &rl); err != nil {
		return "Error parsing OpenAI usage data."
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "📊 Usage Report (openai / %s)\n\n", rl.Model)

	now := float64(time.Now().Unix())
	if rl.FiveHourPct != nil {
		resetStr := "unknown"
		if rl.FiveHourResetsAt != nil {
			resetStr = internal.FormatDuration(int(*rl.FiveHourResetsAt - now))
		}
		fmt.Fprintf(&sb, "⏱ Session (5h): %.1f%% (resets in %s)\n", *rl.FiveHourPct, resetStr)
	} else {
		sb.WriteString("⏱ Session (5h): not available\n")
	}

	if rl.SevenDayPct != nil {
		resetStr := "unknown"
		if rl.SevenDayResetsAt != nil {
			resetStr = internal.FormatDuration(int(*rl.SevenDayResetsAt - now))
		}
		fmt.Fprintf(&sb, "📅 Weekly (7d): %.1f%% (resets in %s)\n", *rl.SevenDayPct, resetStr)
	} else {
		sb.WriteString("📅 Weekly (7d): not available\n")
	}

	return sb.String()
}
