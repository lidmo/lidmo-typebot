package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/bridge"
	"github.com/lidmo/lidmo-typebot/internal/config"
	"github.com/lidmo/lidmo-typebot/internal/worker"
)

const secret = "whsec"

// Wire names are spelled out so a renamed constant cannot silently change them.
const (
	sigHeader       = "X-Lidmo-Signature"
	legacySigHeader = "X-Lidmo-Signature-256"
	eventIDHeader   = "X-Lidmo-Event-Id"
)

func mac(msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

func signAt(body string, at time.Time) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	return "t=" + ts + ",v1=" + mac(ts+"."+body)
}

func sign(body string) string { return signAt(body, time.Now()) }

// harness wires a real worker whose handler records dispatched event ids.
func harness(t *testing.T, dedup func(string) (bool, error)) (http.Handler, <-chan string) {
	t.Helper()
	dispatched := make(chan string, 4)
	wk := worker.New(func(_ context.Context, d bridge.ReceivedData) error {
		dispatched <- d.EventID
		return nil
	}, nil)
	t.Cleanup(func() { _ = wk.Shutdown(context.Background()) })
	if dedup == nil {
		dedup = func(string) (bool, error) { return false, nil }
	}
	h := New(config.Config{LidmoWebhookSecret: secret}, wk, dedup)
	return h, dispatched
}

func post(h http.Handler, body, sig string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/webhooks/lidmo", strings.NewReader(body))
	if sig != "" {
		r.Header.Set(sigHeader, sig)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func assertNoDispatch(t *testing.T, ch <-chan string) {
	t.Helper()
	select {
	case e := <-ch:
		t.Fatalf("unexpected dispatch of %q", e)
	case <-time.After(100 * time.Millisecond):
	}
}

const receivedBody = `{"id":"e1","type":"message.received","data":{"provider_message_id":"p1","from":"5511","type":"text","text":"oi"}}`

func TestLidmoWebhook_BadSignature_401_NoDispatch(t *testing.T) {
	h, ch := harness(t, nil)
	rec := post(h, receivedBody, "sha256=deadbeef")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("code = %d, want 401", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_EmptySignature_401(t *testing.T) {
	h, ch := harness(t, nil)
	rec := post(h, receivedBody, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("code = %d, want 401", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_MessageReceived_Verifies_Acks2xx_Dispatches(t *testing.T) {
	h, ch := harness(t, nil)
	rec := post(h, receivedBody, sign(receivedBody))
	if rec.Code < 200 || rec.Code > 299 {
		t.Errorf("code = %d, want 2xx", rec.Code)
	}
	select {
	case e := <-ch:
		if e != "e1" {
			t.Errorf("dispatched event = %q, want e1", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no dispatch")
	}
	assertNoDispatch(t, ch) // exactly one
}

func TestLidmoWebhook_DuplicateEventID_Acks2xx_NoDispatch(t *testing.T) {
	h, ch := harness(t, func(string) (bool, error) { return true, nil })
	rec := post(h, receivedBody, sign(receivedBody))
	if rec.Code < 200 || rec.Code > 299 {
		t.Errorf("code = %d, want 2xx", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_NonReceivedEvent_Acks2xxIgnored(t *testing.T) {
	body := `{"id":"x","type":"message.status","data":{}}`
	h, ch := harness(t, nil)
	rec := post(h, body, sign(body))
	if rec.Code < 200 || rec.Code > 299 {
		t.Errorf("code = %d, want 2xx", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_LegacyBodyOnlySignature_401_NoFallback(t *testing.T) {
	h, ch := harness(t, nil)
	r := httptest.NewRequest(http.MethodPost, "/webhooks/lidmo", strings.NewReader(receivedBody))
	r.Header.Set(legacySigHeader, "sha256="+mac(receivedBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("code = %d, want 401", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_StaleSignature_401_NoDispatch(t *testing.T) {
	h, ch := harness(t, nil)
	rec := post(h, receivedBody, signAt(receivedBody, time.Now().Add(-10*time.Minute)))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("code = %d, want 401", rec.Code)
	}
	assertNoDispatch(t, ch)
}

func TestLidmoWebhook_DedupKeysOffBodyID_NotEventIDHeader(t *testing.T) {
	var asked []string
	seen := map[string]bool{}
	h, ch := harness(t, func(id string) (bool, error) {
		asked = append(asked, id)
		done := seen[id]
		seen[id] = true
		return done, nil
	})
	for _, headerID := range []string{"hdr-a", "hdr-b"} {
		r := httptest.NewRequest(http.MethodPost, "/webhooks/lidmo", strings.NewReader(receivedBody))
		r.Header.Set(sigHeader, sign(receivedBody))
		r.Header.Set(eventIDHeader, headerID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("code = %d, want 200", rec.Code)
		}
	}
	if got := strings.Join(asked, ","); got != "e1,e1" {
		t.Errorf("dedup keys = %q, want e1,e1", got)
	}
	select {
	case e := <-ch:
		if e != "e1" {
			t.Errorf("dispatched event = %q, want e1", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no dispatch")
	}
	assertNoDispatch(t, ch) // the repeat is deduped
}

func TestHealthz_200(t *testing.T) {
	h, _ := harness(t, nil)
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Errorf("code = %d, want 200", rec.Code)
	}
}
