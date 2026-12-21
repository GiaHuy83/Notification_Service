# Notification Service — AI Agent Integration Guide

Standalone, stateless Notification Service built in Go 1.22, sharing Supabase PostgreSQL with `Auth App` (`public`) and `Payment Gateway` (`payments`) inside its own isolated `notifications` schema.

## 1. Channels & Automatic Fallback
- `EMAIL`: **Resend** (priority 10) → automatic fallback to **SMTP** (priority 20) on transient 5xx/network errors.
- `WEBHOOK`: **Discord Webhook** (priority 10) → **Telegram Bot** (priority 20), or specify `"provider": "discord"` / `"telegram"` directly.

## 2. REST API (Auth: `X-API-Key`)

### Send Single Notification (`POST /api/v1/notifications`)
Required headers: `X-API-Key`, `Idempotency-Key`.
```json
{
  "channel": "WEBHOOK",
  "provider": "discord",
  "recipient": "default",
  "subject": "Payment Succeeded",
  "body": "Order **{{order_id}}** paid by {{user_name}}!",
  "variables": { "order_id": "ORD-1001", "user_name": "Huy" }
}
```
Or using a stored template:
```json
{
  "channel": "EMAIL",
  "recipient": "user@example.com",
  "template_id": "otp_login",
  "variables": { "user_name": "Huy", "otp_code": "482910" }
}
```

### Batch Send (`POST /api/v1/notifications/batch`)
Up to 100 items per request (`{"items": [...]}`). Each item gets deterministic idempotency key `<Idempotency-Key>:<index>`.

### Check Status & Attempts (`GET /api/v1/notifications/{id}`)
Returns status (`PENDING`, `RETRYING`, `SENT`, `FAILED`) and full `attempts` audit trail.

## 3. Reliability & Security
- **Strict Template Validation**: Missing `{{variable}}` placeholders fail with `400 Bad Request` before enqueueing.
- **Retry Policy**: Bounded exponential backoff (max 3 attempts) for transient errors (`429`, `5xx`, timeout). Permanent `4xx` errors fail immediately without retrying.
- **Log Masking**: Sensitive variables (`otp`, `otp_code`, `token`, `password`, `secret`) are automatically redacted in application logs.
