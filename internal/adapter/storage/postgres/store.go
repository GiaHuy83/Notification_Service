package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"

	"notification-service/internal/domain"
)

var validSchemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Store implements domain.NotificationRepository backed by Supabase PostgreSQL
// in an isolated schema (default: `notifications`).
type Store struct {
	db     *sql.DB
	schema string
}

// New wraps an open *sql.DB bound to the given schema.
func New(db *sql.DB, schema string) (*Store, error) {
	if schema == "" {
		schema = "notifications"
	}
	if !validSchemaRe.MatchString(schema) {
		return nil, fmt.Errorf("invalid postgres schema name %q", schema)
	}
	return &Store{db: db, schema: schema}, nil
}

func (s *Store) tbl(name string) string {
	return s.schema + "." + name
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// Migrate idempotently creates the isolated schema, tables, indexes, and RLS policies.
func (s *Store) Migrate(ctx context.Context) error {
	stmts := []string{
		fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s`, s.schema),
		fmt.Sprintf(`REVOKE ALL ON SCHEMA %s FROM PUBLIC`, s.schema),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id                 TEXT PRIMARY KEY,
			idempotency_key    TEXT NOT NULL UNIQUE,
			request_hash       TEXT NOT NULL,
			channel            TEXT NOT NULL CHECK (channel IN ('EMAIL','WEBHOOK','PUSH','SMS')),
			provider           TEXT NOT NULL DEFAULT '',
			recipient          TEXT NOT NULL,
			template_id        TEXT NOT NULL DEFAULT '',
			subject            TEXT NOT NULL DEFAULT '',
			body               TEXT NOT NULL DEFAULT '',
			format             TEXT NOT NULL DEFAULT 'html' CHECK (format IN ('html','markdown','text')),
			metadata           JSONB NOT NULL DEFAULT '{}'::jsonb,
			status             TEXT NOT NULL CHECK (status IN ('PENDING','RETRYING','SENT','FAILED')),
			attempt_count      INTEGER NOT NULL DEFAULT 0,
			external_id        TEXT NOT NULL DEFAULT '',
			last_error         TEXT NOT NULL DEFAULT '',
			sent_at            TIMESTAMPTZ,
			created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("notifications")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_status_created ON %s (status, created_at DESC)`, s.schema, s.tbl("notifications")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_channel_created ON %s (channel, created_at DESC)`, s.schema, s.tbl("notifications")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_recipient ON %s (recipient)`, s.schema, s.tbl("notifications")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			notification_id    TEXT NOT NULL REFERENCES %s (id) ON DELETE CASCADE,
			attempt_number     INTEGER NOT NULL,
			provider           TEXT NOT NULL,
			status             TEXT NOT NULL CHECK (status IN ('SENT','FAILED')),
			http_status        INTEGER NOT NULL DEFAULT 0,
			external_id        TEXT NOT NULL DEFAULT '',
			raw_response       TEXT NOT NULL DEFAULT '',
			error_message      TEXT NOT NULL DEFAULT '',
			is_transient       BOOLEAN NOT NULL DEFAULT FALSE,
			created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("notification_attempts"), s.tbl("notifications")),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_%s_attempts_notif ON %s (notification_id, attempt_number ASC)`, s.schema, s.tbl("notification_attempts")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id                 TEXT PRIMARY KEY,
			name               TEXT NOT NULL,
			channel            TEXT NOT NULL CHECK (channel IN ('EMAIL','WEBHOOK','PUSH','SMS')),
			format             TEXT NOT NULL DEFAULT 'html' CHECK (format IN ('html','markdown','text')),
			subject            TEXT NOT NULL DEFAULT '',
			body               TEXT NOT NULL,
			description        TEXT NOT NULL DEFAULT '',
			created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("templates")),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			provider           TEXT PRIMARY KEY CHECK (provider IN ('resend','smtp','discord','telegram')),
			channel            TEXT NOT NULL CHECK (channel IN ('EMAIL','WEBHOOK','PUSH','SMS')),
			enabled            BOOLEAN NOT NULL DEFAULT FALSE,
			priority           INTEGER NOT NULL DEFAULT 10,
			config             JSONB NOT NULL DEFAULT '{}'::jsonb,
			updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`, s.tbl("provider_configs")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("notifications")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("notification_attempts")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("templates")),
		fmt.Sprintf(`ALTER TABLE %s ENABLE ROW LEVEL SECURITY`, s.tbl("provider_configs")),
	}

	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate failed: %w", err)
		}
	}
	return nil
}

const notifCols = `id, idempotency_key, request_hash, channel, provider, recipient,
	template_id, subject, body, format, metadata, status, attempt_count,
	external_id, last_error, sent_at, created_at, updated_at`

func scanNotification(row interface{ Scan(dest ...any) error }) (*domain.Notification, error) {
	var n domain.Notification
	var channel, status string
	var metaBytes []byte
	var sentAt sql.NullTime

	err := row.Scan(
		&n.ID, &n.IdempotencyKey, &n.RequestHash, &channel, &n.Provider, &n.Recipient,
		&n.TemplateID, &n.Subject, &n.Body, &n.Format, &metaBytes, &status, &n.AttemptCount,
		&n.ExternalID, &n.LastError, &sentAt, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, err
	}
	n.Channel = domain.ChannelType(channel)
	n.Status = domain.NotificationStatus(status)
	if sentAt.Valid {
		t := sentAt.Time.UTC()
		n.SentAt = &t
	}
	if len(metaBytes) > 0 {
		_ = json.Unmarshal(metaBytes, &n.Metadata)
	}
	return &n, nil
}

func (s *Store) CreateNotification(ctx context.Context, n *domain.Notification) error {
	metaJSON := []byte("{}")
	if len(n.Metadata) > 0 {
		b, err := json.Marshal(n.Metadata)
		if err != nil {
			return err
		}
		metaJSON = b
	}

	q := fmt.Sprintf(`INSERT INTO %s (
		id, idempotency_key, request_hash, channel, provider, recipient,
		template_id, subject, body, format, metadata, status, attempt_count,
		external_id, last_error, sent_at, created_at, updated_at
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, s.tbl("notifications"))

	_, err := s.db.ExecContext(ctx, q,
		n.ID, n.IdempotencyKey, n.RequestHash, string(n.Channel), n.Provider, n.Recipient,
		n.TemplateID, n.Subject, n.Body, n.Format, metaJSON, string(n.Status), n.AttemptCount,
		n.ExternalID, n.LastError, n.SentAt, n.CreatedAt, n.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrIdempotencyConflict
		}
		return err
	}
	return nil
}

func (s *Store) GetNotificationByID(ctx context.Context, id string) (*domain.Notification, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE id = $1`, notifCols, s.tbl("notifications"))
	return scanNotification(s.db.QueryRowContext(ctx, q, id))
}

func (s *Store) GetNotificationByIdempotencyKey(ctx context.Context, key string) (*domain.Notification, error) {
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE idempotency_key = $1`, notifCols, s.tbl("notifications"))
	return scanNotification(s.db.QueryRowContext(ctx, q, key))
}

func (s *Store) UpdateNotificationStatus(ctx context.Context, id string, status domain.NotificationStatus, provider, externalID, lastError string, attemptCount int) error {
	var sentAt any
	if status == domain.StatusSent {
		now := time.Now().UTC()
		sentAt = now
	}
	q := fmt.Sprintf(`UPDATE %s SET
		status = $1,
		provider = CASE WHEN $2 <> '' THEN $2 ELSE provider END,
		external_id = CASE WHEN $3 <> '' THEN $3 ELSE external_id END,
		last_error = $4,
		attempt_count = $5,
		sent_at = COALESCE($6, sent_at),
		updated_at = NOW()
		WHERE id = $7`, s.tbl("notifications"))
	_, err := s.db.ExecContext(ctx, q, string(status), provider, externalID, lastError, attemptCount, sentAt, id)
	return err
}

func (s *Store) RecordAttempt(ctx context.Context, a domain.NotificationAttempt) error {
	q := fmt.Sprintf(`INSERT INTO %s (
		notification_id, attempt_number, provider, status, http_status,
		external_id, raw_response, error_message, is_transient
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.tbl("notification_attempts"))
	_, err := s.db.ExecContext(ctx, q,
		a.NotificationID, a.AttemptNumber, a.Provider, a.Status, a.HTTPStatus,
		a.ExternalID, a.RawResponse, a.ErrorMessage, a.IsTransient,
	)
	return err
}

func (s *Store) ListAttempts(ctx context.Context, notificationID string) ([]domain.NotificationAttempt, error) {
	q := fmt.Sprintf(`SELECT id, notification_id, attempt_number, provider, status, http_status,
		external_id, raw_response, error_message, is_transient, created_at
		FROM %s WHERE notification_id = $1 ORDER BY attempt_number ASC`, s.tbl("notification_attempts"))
	rows, err := s.db.QueryContext(ctx, q, notificationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.NotificationAttempt
	for rows.Next() {
		var a domain.NotificationAttempt
		if err := rows.Scan(&a.ID, &a.NotificationID, &a.AttemptNumber, &a.Provider, &a.Status,
			&a.HTTPStatus, &a.ExternalID, &a.RawResponse, &a.ErrorMessage, &a.IsTransient, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ListNotifications(ctx context.Context, filter domain.ListNotificationsFilter) ([]*domain.Notification, int64, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var conds []string
	var args []any
	idx := 1

	if filter.Status != "" {
		conds = append(conds, fmt.Sprintf("status = $%d", idx))
		args = append(args, string(filter.Status))
		idx++
	}
	if filter.Channel != "" {
		conds = append(conds, fmt.Sprintf("channel = $%d", idx))
		args = append(args, string(filter.Channel))
		idx++
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		conds = append(conds, fmt.Sprintf("(id ILIKE $%d OR recipient ILIKE $%d OR subject ILIKE $%d OR template_id ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, like)
		idx++
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s%s`, s.tbl("notifications"), where), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := fmt.Sprintf(`SELECT %s FROM %s%s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`,
		notifCols, s.tbl("notifications"), where, idx, idx+1)
	rows, err := s.db.QueryContext(ctx, listQ, append(append([]any{}, args...), limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []*domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	return out, total, rows.Err()
}

func (s *Store) GetStats(ctx context.Context) (*domain.NotificationStats, error) {
	stats := &domain.NotificationStats{}
	q := fmt.Sprintf(`SELECT status, COUNT(*) FROM %s GROUP BY status`, s.tbl("notifications"))
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var st string
		var cnt int64
		if err := rows.Scan(&st, &cnt); err != nil {
			return nil, err
		}
		stats.TotalCount += cnt
		switch domain.NotificationStatus(st) {
		case domain.StatusSent:
			stats.SentCount += cnt
		case domain.StatusPending:
			stats.PendingCount += cnt
		case domain.StatusRetrying:
			stats.RetryingCount += cnt
		case domain.StatusFailed:
			stats.FailedCount += cnt
		}
	}
	return stats, rows.Err()
}

func (s *Store) UpsertTemplate(ctx context.Context, tpl domain.Template) error {
	q := fmt.Sprintf(`INSERT INTO %s (id, name, channel, format, subject, body, description, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,NOW())
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			channel = EXCLUDED.channel,
			format = EXCLUDED.format,
			subject = EXCLUDED.subject,
			body = EXCLUDED.body,
			description = EXCLUDED.description,
			updated_at = NOW()`, s.tbl("templates"))
	_, err := s.db.ExecContext(ctx, q, tpl.ID, tpl.Name, string(tpl.Channel), tpl.Format, tpl.Subject, tpl.Body, tpl.Description)
	return err
}

func (s *Store) GetTemplate(ctx context.Context, id string) (*domain.Template, error) {
	q := fmt.Sprintf(`SELECT id, name, channel, format, subject, body, description, created_at, updated_at FROM %s WHERE id = $1`, s.tbl("templates"))
	var t domain.Template
	var ch string
	err := s.db.QueryRowContext(ctx, q, id).Scan(&t.ID, &t.Name, &ch, &t.Format, &t.Subject, &t.Body, &t.Description, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrTemplateNotFound
		}
		return nil, err
	}
	t.Channel = domain.ChannelType(ch)
	return &t, nil
}

func (s *Store) ListTemplates(ctx context.Context) ([]domain.Template, error) {
	q := fmt.Sprintf(`SELECT id, name, channel, format, subject, body, description, created_at, updated_at FROM %s ORDER BY id ASC`, s.tbl("templates"))
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Template
	for rows.Next() {
		var t domain.Template
		var ch string
		if err := rows.Scan(&t.ID, &t.Name, &ch, &t.Format, &t.Subject, &t.Body, &t.Description, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Channel = domain.ChannelType(ch)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteTemplate(ctx context.Context, id string) error {
	q := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, s.tbl("templates"))
	_, err := s.db.ExecContext(ctx, q, id)
	return err
}

func (s *Store) UpsertProviderConfig(ctx context.Context, rec domain.ProviderConfigRecord) error {
	cfgJSON := []byte("{}")
	if len(rec.Config) > 0 {
		b, err := json.Marshal(rec.Config)
		if err != nil {
			return err
		}
		cfgJSON = b
	}
	q := fmt.Sprintf(`INSERT INTO %s (provider, channel, enabled, priority, config, updated_at)
		VALUES ($1,$2,$3,$4,$5,NOW())
		ON CONFLICT (provider) DO UPDATE SET
			channel = EXCLUDED.channel,
			enabled = EXCLUDED.enabled,
			priority = EXCLUDED.priority,
			config = EXCLUDED.config,
			updated_at = NOW()`, s.tbl("provider_configs"))
	_, err := s.db.ExecContext(ctx, q, strings.ToLower(rec.Provider), string(rec.Channel), rec.Enabled, rec.Priority, cfgJSON)
	return err
}

func (s *Store) GetProviderConfig(ctx context.Context, provider string) (*domain.ProviderConfigRecord, error) {
	q := fmt.Sprintf(`SELECT provider, channel, enabled, priority, config, updated_at FROM %s WHERE provider = $1`, s.tbl("provider_configs"))
	var rec domain.ProviderConfigRecord
	var ch string
	var cfgBytes []byte
	err := s.db.QueryRowContext(ctx, q, strings.ToLower(strings.TrimSpace(provider))).Scan(
		&rec.Provider, &ch, &rec.Enabled, &rec.Priority, &cfgBytes, &rec.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrProviderNotFound
		}
		return nil, err
	}
	rec.Channel = domain.ChannelType(ch)
	rec.Config = make(map[string]string)
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &rec.Config)
	}
	return &rec, nil
}

func (s *Store) ListProviderConfigs(ctx context.Context) ([]domain.ProviderConfigRecord, error) {
	q := fmt.Sprintf(`SELECT provider, channel, enabled, priority, config, updated_at FROM %s ORDER BY priority ASC, provider ASC`, s.tbl("provider_configs"))
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ProviderConfigRecord
	for rows.Next() {
		var rec domain.ProviderConfigRecord
		var ch string
		var cfgBytes []byte
		if err := rows.Scan(&rec.Provider, &ch, &rec.Enabled, &rec.Priority, &cfgBytes, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		rec.Channel = domain.ChannelType(ch)
		rec.Config = make(map[string]string)
		if len(cfgBytes) > 0 {
			_ = json.Unmarshal(cfgBytes, &rec.Config)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return false
}
