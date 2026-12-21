package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"

	"notification-service/internal/adapter/console"
	"notification-service/internal/adapter/dispatcher"
	httpserver "notification-service/internal/adapter/http"
	"notification-service/internal/adapter/mcp"
	"notification-service/internal/adapter/provider"
	"notification-service/internal/adapter/provider/discord"
	"notification-service/internal/adapter/provider/resend"
	"notification-service/internal/adapter/provider/smtp"
	"notification-service/internal/adapter/provider/telegram"
	"notification-service/internal/adapter/storage/memory"
	"notification-service/internal/adapter/storage/postgres"
	"notification-service/internal/config"
	"notification-service/internal/domain"
	"notification-service/internal/service"
	"notification-service/internal/template"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration error", "err", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	// 1. Storage (Shared Supabase PostgreSQL in isolated `notifications` schema)
	var repo domain.NotificationRepository
	var db *sql.DB

	if cfg.DatabaseURL != "" {
		db, err = sql.Open("postgres", cfg.DatabaseURL)
		if err != nil {
			logger.Error("failed to open postgres connection", "err", err)
			os.Exit(1)
		}
		db.SetMaxOpenConns(cfg.DBMaxOpen)
		db.SetMaxIdleConns(cfg.DBMaxIdle)
		db.SetConnMaxLifetime(30 * time.Minute)
		defer db.Close()

		pgStore, err := postgres.New(db, cfg.DBSchema)
		if err != nil {
			logger.Error("failed to initialize postgres store", "err", err)
			os.Exit(1)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := pgStore.Ping(ctx); err != nil {
			cancel()
			logger.Error("failed to ping postgres database", "err", err)
			os.Exit(1)
		}
		if cfg.DBAutoMigrate {
			if err := pgStore.Migrate(ctx); err != nil {
				cancel()
				logger.Error("failed to run schema migration", "schema", cfg.DBSchema, "err", err)
				os.Exit(1)
			}
			logger.Info("database schema ready", "schema", cfg.DBSchema)
		}
		cancel()
		repo = pgStore
	} else {
		logger.Warn("DATABASE_URL not set; using ephemeral in-memory storage")
		repo = memory.New()
	}

	// 2. Register Env-Configured Providers (with Priority for Automatic Fallback)
	registry := provider.NewRegistry()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	if cfg.Resend.Enabled {
		_ = registry.Register(resend.New(resend.Config{
			BaseURL:   cfg.Resend.BaseURL,
			APIKey:    cfg.Resend.APIKey,
			FromEmail: cfg.Resend.FromEmail,
		}, httpClient), 10)
	}
	if cfg.SMTP.Enabled {
		_ = registry.Register(smtp.New(smtp.Config{
			Host:      cfg.SMTP.Host,
			Port:      cfg.SMTP.Port,
			Username:  cfg.SMTP.Username,
			Password:  cfg.SMTP.Password,
			FromEmail: cfg.SMTP.FromEmail,
		}), 20)
	}
	if cfg.Discord.Enabled {
		_ = registry.Register(discord.New(discord.Config{
			DefaultWebhookURL: cfg.Discord.DefaultWebhookURL,
			Username:          cfg.Discord.Username,
			AvatarURL:         cfg.Discord.AvatarURL,
		}, httpClient), 10)
	}
	if cfg.Telegram.Enabled {
		_ = registry.Register(telegram.New(telegram.Config{
			APIBaseURL:    cfg.Telegram.APIBaseURL,
			BotToken:      cfg.Telegram.BotToken,
			DefaultChatID: cfg.Telegram.DefaultChatID,
		}, httpClient), 20)
	}

	// 3. Core Service + Async Worker Pool + DB Hot-Reload Providers
	notifSvc := service.NewNotificationService(
		repo,
		registry,
		template.NewEngine(),
		cfg.RetryMaxAttempts,
		cfg.RetryBaseDelay,
		logger,
	)

	workerPool := dispatcher.NewWorkerPool(cfg.WorkerConcurrency, 512, notifSvc.DeliverByID)
	notifSvc.SetDispatcher(workerPool)

	loadCtx, loadCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := notifSvc.LoadProvidersFromDB(loadCtx); err != nil {
		logger.Warn("failed to load dynamic provider configs from DB", "err", err)
	}
	loadCancel()

	// 4. Mount REST API + Embedded Admin Console (/console) + Streamable HTTP MCP (/mcp)
	apiServer := httpserver.New(notifSvc, cfg.APIKeys, logger)

	consoleHandler := console.NewHandler(notifSvc, cfg.APIKeys, cfg.AppURL, cfg.DBSchema)
	apiServer.MountConsole(consoleHandler)

	mcpServer := mcp.NewServer(mcp.Config{
		BaseURL:      cfg.AppURL,
		APIKey:       cfg.APIKeys[0],
		APIKeys:      cfg.APIKeys,
		GuidePath:    "AI_GUIDE.md",
		MCPGuidePath: "MCP_GUIDE.md",
		SchemaPath:   "migrations/001_init_notifications_schema.sql",
	}, mcp.NewInProcessClient(apiServer))
	apiServer.MountMCP(mcpServer)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("notification service listening",
			"addr", srv.Addr,
			"schema", cfg.DBSchema,
			"providers", registry.ListByChannel(),
			"console_url", cfg.AppURL+"/console",
			"mcp_endpoint", cfg.AppURL+"/mcp",
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP shutdown error", "err", err)
	}
	workerPool.Close()
	logger.Info("shutdown complete")
}

func newLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(format, "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
