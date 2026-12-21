package main

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/config"
)

func TestRun_HealthzResponds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	cfg := config.Config{
		LidmoBaseURL:    "https://api.test",
		LidmoAPIKey:     "k",
		LidmoAssetFrom:  "111",
		TypebotBaseURL:  "https://bot.test",
		TypebotPublicID: "flow",
		TypebotAPIToken: "t",
		PublicBaseURL:   "https://bridge.test",
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, cfg, filepath.Join(t.TempDir(), "s.db"), ln) }()

	url := "http://" + ln.Addr().String() + "/healthz"
	var code int
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			code = resp.StatusCode
			_ = resp.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code != http.StatusOK {
		t.Errorf("healthz code = %d, want 200", code)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not shut down after context cancel")
	}
}
