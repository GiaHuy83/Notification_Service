-- ============================================================================
-- Notification Service — Supabase PostgreSQL Schema Migration
-- ============================================================================
-- Shares the same Supabase PostgreSQL instance as Auth App (`public`) and
-- Payment Gateway (`payments`), isolated inside its own `notifications` schema.
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS notifications;
REVOKE ALL ON SCHEMA notifications FROM PUBLIC;

-- ----------------------------------------------------------------------------
-- 1. Notification Delivery Ledger + Strict Idempotency
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notifications.notifications (
    id                 TEXT PRIMARY KEY,
    idempotency_key    TEXT NOT NULL UNIQUE,
    request_hash       TEXT NOT NULL,
    channel            TEXT NOT NULL CHECK (channel IN ('EMAIL', 'WEBHOOK', 'PUSH', 'SMS')),
    provider           TEXT NOT NULL DEFAULT '',
    recipient          TEXT NOT NULL,
    template_id        TEXT NOT NULL DEFAULT '',
    subject            TEXT NOT NULL DEFAULT '',
    body               TEXT NOT NULL DEFAULT '',
    format             TEXT NOT NULL DEFAULT 'html' CHECK (format IN ('html', 'markdown', 'text')),
    metadata           JSONB NOT NULL DEFAULT '{}'::jsonb,
    status             TEXT NOT NULL CHECK (status IN ('PENDING', 'RETRYING', 'SENT', 'FAILED')),
    attempt_count      INTEGER NOT NULL DEFAULT 0,
    external_id        TEXT NOT NULL DEFAULT '',
    last_error         TEXT NOT NULL DEFAULT '',
    sent_at            TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notifications_status_created
    ON notifications.notifications (status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_notifications_channel_created
    ON notifications.notifications (channel, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_notifications_recipient
    ON notifications.notifications (recipient);

-- ----------------------------------------------------------------------------
-- 2. Delivery Attempt Audit Logs (Retry & Fallback History)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notifications.notification_attempts (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    notification_id    TEXT NOT NULL REFERENCES notifications.notifications (id) ON DELETE CASCADE,
    attempt_number     INTEGER NOT NULL,
    provider           TEXT NOT NULL,
    status             TEXT NOT NULL CHECK (status IN ('SENT', 'FAILED')),
    http_status        INTEGER NOT NULL DEFAULT 0,
    external_id        TEXT NOT NULL DEFAULT '',
    raw_response       TEXT NOT NULL DEFAULT '',
    error_message      TEXT NOT NULL DEFAULT '',
    is_transient       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notification_attempts_notif_id
    ON notifications.notification_attempts (notification_id, attempt_number ASC);

-- ----------------------------------------------------------------------------
-- 3. Reusable Notification Templates ({{variable}} substitution)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notifications.templates (
    id                 TEXT PRIMARY KEY,
    name               TEXT NOT NULL,
    channel            TEXT NOT NULL CHECK (channel IN ('EMAIL', 'WEBHOOK', 'PUSH', 'SMS')),
    format             TEXT NOT NULL DEFAULT 'html' CHECK (format IN ('html', 'markdown', 'text')),
    subject            TEXT NOT NULL DEFAULT '',
    body               TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 4. Dynamic Provider Credentials (Hot-reloaded via Admin Console)
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notifications.provider_configs (
    provider           TEXT PRIMARY KEY CHECK (provider IN ('resend', 'smtp', 'discord', 'telegram')),
    channel            TEXT NOT NULL CHECK (channel IN ('EMAIL', 'WEBHOOK', 'PUSH', 'SMS')),
    enabled            BOOLEAN NOT NULL DEFAULT FALSE,
    priority           INTEGER NOT NULL DEFAULT 10,
    config             JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 5. Security: Enable Row Level Security on all tables
-- ----------------------------------------------------------------------------
ALTER TABLE notifications.notifications         ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications.notification_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications.templates             ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications.provider_configs      ENABLE ROW LEVEL SECURITY;
