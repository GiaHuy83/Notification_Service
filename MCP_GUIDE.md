# Notification Service — MCP Server Guide

Connect any AI Agent via Streamable HTTP (`/mcp`) using `mcp.example.json`:

```json
{
  "mcpServers": {
    "notification-service": {
      "url": "http://localhost:8081/mcp",
      "headers": {
        "X-API-Key": "notif-dev-key-change-me"
      }
    }
  }
}
```

## Available MCP Tools
- `check_health` — DB status & active providers per channel
- `send_notification` — Send Email / Discord / Telegram notification with `Idempotency-Key`
- `get_notification` — Inspect delivery status and attempt logs
- `list_templates` / `upsert_template` — Manage `{{variable}}` templates
- `get_integration_guide` — Read `AI_GUIDE.md`
