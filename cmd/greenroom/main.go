package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Redeye04/Greenroom/internal/api"
	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/docs"
	"github.com/Redeye04/Greenroom/internal/event"
	"github.com/Redeye04/Greenroom/internal/finance"
	"github.com/Redeye04/Greenroom/internal/publish"
	"github.com/Redeye04/Greenroom/internal/storage"
	"github.com/Redeye04/Greenroom/internal/timeline"
	"github.com/Redeye04/Greenroom/internal/webui"
)

const Version = "0.1.0-dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "version", "--version", "-v":
		fmt.Printf("greenroom %s\n", Version)
		return
	case "migrate":
		if err := runMigrate(); err != nil {
			slog.Error("migration failed", "error", err)
			os.Exit(1)
		}
		slog.Info("migrations applied cleanly")
		return
	case "serve":
		if err := runServe(); err != nil {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Greenroom %s — Open-Source Event OS\n\nUsage:\n  greenroom serve     Start the Greenroom server (default)\n  greenroom migrate   Apply database migrations and exit\n  greenroom version   Print version\n", Version)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func runMigrate() error {
	ctx := context.Background()
	database, err := db.Open(ctx, envOr("GREENROOM_DB_DRIVER", "sqlite"), envOr("GREENROOM_DB_DSN", "./data/greenroom.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	return database.Migrate(ctx)
}

func runServe() error {
	ctx := context.Background()
	driver := envOr("GREENROOM_DB_DRIVER", "sqlite")
	dsn := envOr("GREENROOM_DB_DSN", "./data/greenroom.db")
	addr := envOr("GREENROOM_ADDR", ":8080")
	storageDir := envOr("GREENROOM_STORAGE_DIR", "./data/uploads")
	seedDemo := strings.ToLower(envOr("GREENROOM_SEED_DEMO", "true")) != "false"

	database, err := db.Open(ctx, driver, dsn)
	if err != nil {
		return err
	}
	defer database.Close()

	if err := database.Migrate(ctx); err != nil {
		return err
	}

	objStore, err := storage.NewLocalStore(storageDir)
	if err != nil {
		return err
	}

	authSvc := auth.NewService(database)
	tlSvc := timeline.NewService(database)
	docSvc := docs.NewService(database)
	finSvc := finance.NewService(database, objStore)
	pubSvc := publish.NewService(database)
	eventSvc := event.NewService(database, authSvc, tlSvc, docSvc, finSvc, pubSvc)

	if seedDemo {
		if err := eventSvc.SeedDemoIfEmpty(ctx); err != nil {
			slog.Warn("could not seed demo hackathon", "error", err)
		}
	}

	srv := &api.Server{
		Events:    eventSvc,
		Auth:      authSvc,
		Timeline:  tlSvc,
		Docs:      docSvc,
		Finance:   finSvc,
		Publish:   pubSvc,
		Store:     objStore,
		UIHandler: webui.Handler(),
		AllowDemo: seedDemo,
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("shutting down Greenroom gracefully")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
	}()

	displayURL := addr
	if strings.HasPrefix(addr, ":") {
		displayURL = "http://localhost" + addr
	}
	slog.Info("Greenroom backstage ready",
		"url", displayURL,
		"public_demo", displayURL+"/p/hackvalley-2026",
		"receipt_drop", displayURL+"/drop/demo-drop-hackvalley-2026",
		"crew_cue", displayURL+"/crew/demo-crew-hackvalley-2026",
		"db_driver", driver,
	)

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
