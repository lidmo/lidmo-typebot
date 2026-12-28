// Package httpserver exposes the connector's single inbound surface: a signed
// relay webhook (ack-then-async) and a liveness probe.
package httpserver

import (
	"io"
	"net/http"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/bridge"
	"github.com/lidmo/lidmo-typebot/internal/config"
	"github.com/lidmo/lidmo-typebot/internal/lidmo"
	"github.com/lidmo/lidmo-typebot/internal/worker"
)

const maxBody = 1 << 20 // 1 MiB

// New builds the HTTP handler. dedup is a cheap first-line read of the event
// store (the worker re-checks under the per-phone lock).
func New(cfg config.Config, wk *worker.Worker, dedup func(eventID string) (bool, error)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /webhooks/lidmo", func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(w, r)
		if !ok {
			return
		}
		// Verify HMAC and freshness before parsing or any side effect.
		// Empty/invalid/stale → 401.
		if !lidmo.VerifyRelaySignature(cfg.LidmoWebhookSecret, r.Header.Get(lidmo.RelaySignatureHeader), body, time.Now()) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		d, ok := bridge.ParseReceived(body)
		if !ok {
			// Not a message.received event: ack and ignore (v1 handles only it).
			w.WriteHeader(http.StatusOK)
			return
		}
		// First-line dedup; on a store error, fall through and let the worker's
		// locked re-check decide.
		if done, err := dedup(d.EventID); err == nil && done {
			w.WriteHeader(http.StatusOK)
			return
		}
		wk.Submit(d)
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		w.WriteHeader(http.StatusBadRequest)
		return nil, false
	}
	return body, true
}
