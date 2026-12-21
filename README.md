# Notification Service

Standalone, stateless **Notification Service** in **Go 1.22** (matching `Auth App` and `Payment Gateway`), sharing the same **Supabase PostgreSQL** instance inside an isolated **`notifications`** schema.

## Features
- **Channels & Providers**:
  - `EMAIL`: **Resend API** (Primary) + **SMTP** (Automatic Fallback on 5xx/network errors)
  - `WEBHOOK`: **Discord Webhook** (rich embeds + markdown) + **Telegram Bot API**
- **Template Engine**: `{{variable}}` rendering with strict missing-variable validation & OTP log masking.
- **Strict Idempotency**: `Idempotency-Key` + SHA-256 request fingerprint (`409 Conflict` on payload mismatch).
- **Async Worker Pool**: In-process buffered worker pool (Render Free compatible) behind a pluggable `Dispatcher` interface (ready for Redis/RabbitMQ/Kafka in Phase 2).
- **Admin Console (`/console`)**: Manage Delivery Logs, Hot-Reload Provider Keys (`notifications.provider_configs`), and Templates (`notifications.templates`) without restarting Render.
- **Built-in MCP Server (`/mcp` & `cmd/mcp`)**: JSON-RPC 2.0 Streamable HTTP + Stdio for AI agents.

## Run Locally & Test
```bash
cp .env.example .env
go test -v ./...
go run ./cmd/server
```
