# AI Usage Bot

A Telegram bot that reports AI coding tool usage limits and reset times.

## Supported Providers

- **opencode-go** — scrapes usage data from [opencode.ai](https://opencode.ai) (rolling, weekly, monthly windows)
- **openai** — reads Codex CLI rate limits from local `~/.codex/` files (session 5h + weekly 7d windows)

## Usage

Send `/usage <provider>` to the bot:

```
/usage opencode-go
/usage openai
```

## Configuration

Set the following environment variables (or use a `.env` file):

| Variable | Description |
|----------|-------------|
| `TELEGRAM_BOT_TOKEN` | Telegram bot API token |
| `TELEGRAM_ALLOWED_USER_ID` | Your Telegram user ID |
| `WORKSPACE_ID` | opencode.ai workspace ID |
| `AUTH_COOKIE` | opencode.ai auth cookie |

## Running

```bash
go build -o ai-usage-bot .
./ai-usage-bot
```

## Screenshots

![Phone Screenshot](docs/images/phone_screenshoot.jpg)
