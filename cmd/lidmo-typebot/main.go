// Command lidmo-typebot bridges a WhatsApp number (a lidmo-bsp asset) to a
// single Typebot flow.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/bridge"
	"github.com/lidmo/lidmo-typebot/internal/config"
	"github.com/lidmo/lidmo-typebot/internal/httpserver"
	"github.com/lidmo/lidmo-typebot/internal/lidmo"
	"github.com/lidmo/lidmo-typebot/internal/store"
	"github.com/lidmo/lidmo-typebot/internal/typebot"
	"github.com/lidmo/lidmo-typebot/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		return err
	}
	return serve(ctx, cfg, storePath(), ln)
}

func storePath() string {
	if p := os.Getenv("STORE_PATH"); p != "" {
		return p
	}
	return "state.db"
}

// serve wires every collaborator, serves on ln, and shuts down gracefully when
// ctx is cancelled. Kept dependency-light so it is testable without signals.
func serve(ctx context.Context, cfg config.Config, dbPath string, ln net.Listener) error {
	logger := slog.Default()

	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	httpc := &http.Client{Timeout: 10 * time.Second}
	bot := typebot.NewClient(cfg.TypebotBaseURL, cfg.TypebotPublicID, cfg.TypebotAPIToken, httpc)
	lc := lidmo.NewClient(cfg.LidmoBaseURL, cfg.LidmoAPIKey, httpc)
	br := bridge.New(bot, lc, st, cfg.PrefillMap, cfg.LidmoAssetFrom, logger)
	wk := worker.New(br.HandleReceived, logger)

	srv := &http.Server{Handler: httpserver.New(cfg, wk, st.IsEventProcessed)}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	logger.Info("lidmo-typebot listening", "addr", ln.Addr().String())

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shCtx); err != nil {
		logger.Warn("http shutdown", "error", err)
	}
	if err := wk.Shutdown(shCtx); err != nil {
		logger.Warn("worker shutdown", "error", err)
	}
	return nil
}
