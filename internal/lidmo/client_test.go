package lidmo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testKey = "key_test"

func newServerClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, testKey, srv.Client())
}

func decodeBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return m
}

func TestSendMessage_Text_PostsFromToTypeClientReference(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/messages" {
			t.Errorf("method/path = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		got = decodeBody(t, r)
		w.WriteHeader(http.StatusAccepted)
	})
	err := c.SendMessage(context.Background(), SendRequest{From: "111", To: "5511", Type: "text", Text: "oi", ClientReference: "ref-1"})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if got["channel"] != "whatsapp" || got["from"] != "111" || got["to"] != "5511" || got["type"] != "text" {
		t.Errorf("envelope wrong: %+v", got)
	}
	if got["client_reference"] != "ref-1" {
		t.Errorf("client_reference = %v", got["client_reference"])
	}
	txt, _ := got["text"].(map[string]any)
	if txt["body"] != "oi" {
		t.Errorf("text.body = %v", got["text"])
	}
}

func TestSendMessage_Interactive_Button_PostsBodyAndButtons(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = decodeBody(t, r)
		w.WriteHeader(http.StatusAccepted)
	})
	err := c.SendMessage(context.Background(), SendRequest{
		From: "1", To: "2", Type: "interactive",
		Interactive: &Interactive{
			Kind: "button", Body: "Escolha:",
			Buttons: []Button{{ID: "o1", Title: "Sim"}, {ID: "o2", Title: "Não"}},
		},
		ClientReference: "r",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if got["type"] != "interactive" {
		t.Errorf("type = %v", got["type"])
	}
	inter, _ := got["interactive"].(map[string]any)
	if inter["type"] != "button" || inter["body"] != "Escolha:" {
		t.Errorf("interactive = %+v", inter)
	}
	btns, _ := inter["buttons"].([]any)
	if len(btns) != 2 {
		t.Fatalf("buttons len = %d", len(btns))
	}
	b0, _ := btns[0].(map[string]any)
	if b0["id"] != "o1" || b0["title"] != "Sim" {
		t.Errorf("button[0] = %+v", b0)
	}
}

func TestSendMessage_Interactive_List_PostsSectionsAndButtonText(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = decodeBody(t, r)
		w.WriteHeader(http.StatusAccepted)
	})
	err := c.SendMessage(context.Background(), SendRequest{
		From: "1", To: "2", Type: "interactive",
		Interactive: &Interactive{
			Kind: "list", Body: "Menu", ButtonText: "Ver opções",
			Sections: []Section{{Title: "S1", Rows: []Row{{ID: "r1", Title: "A", Description: "desc"}}}},
		},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	inter, _ := got["interactive"].(map[string]any)
	if inter["type"] != "list" || inter["button_text"] != "Ver opções" {
		t.Errorf("interactive = %+v", inter)
	}
	secs, _ := inter["sections"].([]any)
	if len(secs) != 1 {
		t.Fatalf("sections len = %d", len(secs))
	}
	s0, _ := secs[0].(map[string]any)
	rows, _ := s0["rows"].([]any)
	r0, _ := rows[0].(map[string]any)
	if r0["id"] != "r1" || r0["title"] != "A" || r0["description"] != "desc" {
		t.Errorf("row[0] = %+v", r0)
	}
}

func TestSendMessage_Media_PostsLink(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = decodeBody(t, r)
		w.WriteHeader(http.StatusAccepted)
	})
	err := c.SendMessage(context.Background(), SendRequest{
		From: "1", To: "2", Type: "image",
		Media: &MediaRef{Kind: "image", Link: "https://cdn.test/a.png", Caption: "cap"},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	media, _ := got["media"].(map[string]any)
	if media["kind"] != "image" || media["link"] != "https://cdn.test/a.png" || media["caption"] != "cap" {
		t.Errorf("media = %+v", media)
	}
	if _, present := media["id"]; present {
		t.Errorf("media.id should be omitted, got %+v", media)
	}
}

func TestSendMessage_Media_PostsID(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = decodeBody(t, r)
		w.WriteHeader(http.StatusAccepted)
	})
	err := c.SendMessage(context.Background(), SendRequest{
		From: "1", To: "2", Type: "audio",
		Media: &MediaRef{Kind: "audio", ID: "mid-9"},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	media, _ := got["media"].(map[string]any)
	if media["kind"] != "audio" || media["id"] != "mid-9" {
		t.Errorf("media = %+v", media)
	}
}

func TestSendMessage_SuspendedTenant_ReturnsIsSuspendedTrue(t *testing.T) {
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
	})
	err := c.SendMessage(context.Background(), SendRequest{From: "1", To: "2", Type: "text", Text: "x"})
	if err == nil || !IsSuspended(err) {
		t.Fatalf("IsSuspended = false, err = %v", err)
	}
}

func TestUploadMedia_SendsMultipartReturnsID(t *testing.T) {
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/media" || r.URL.Query().Get("asset") != "111" {
			t.Errorf("path/query = %s ?%s", r.URL.Path, r.URL.RawQuery)
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer f.Close()
		data, _ := io.ReadAll(f)
		if string(data) != "PNGDATA" {
			t.Errorf("file data = %q", data)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "up-7"})
	})
	id, err := c.UploadMedia(context.Background(), "111", "a.png", "image/png", strings.NewReader("PNGDATA"))
	if err != nil {
		t.Fatalf("UploadMedia: %v", err)
	}
	if id != "up-7" {
		t.Errorf("id = %q", id)
	}
}

func TestDownloadMedia_PrefixesRelativePath_SetsAuthHeader(t *testing.T) {
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/media/x" || r.URL.Query().Get("asset") != "y" {
			t.Errorf("path/query = %s ?%s", r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("JPEG"))
	})
	data, ct, err := c.DownloadMedia(context.Background(), "/v1/media/x?asset=y")
	if err != nil {
		t.Fatalf("DownloadMedia: %v", err)
	}
	if string(data) != "JPEG" || ct != "image/jpeg" {
		t.Errorf("data/ct = %q %q", data, ct)
	}
}

func TestRegisterWebhookEndpoint_PostsURLAssetsEvents_ReturnsSecret(t *testing.T) {
	var got map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/webhook-endpoints" {
			t.Errorf("method/path = %s %s", r.Method, r.URL.Path)
		}
		got = decodeBody(t, r)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "we-1", "signing_secret": "whsec-abc"})
	})
	sec, err := c.RegisterWebhookEndpoint(context.Background(), "https://x/webhooks/lidmo", []string{"111"}, []string{"message.received"})
	if err != nil {
		t.Fatalf("RegisterWebhookEndpoint: %v", err)
	}
	if sec != "whsec-abc" {
		t.Errorf("secret = %q", sec)
	}
	if got["url"] != "https://x/webhooks/lidmo" {
		t.Errorf("url = %v", got["url"])
	}
	events, _ := got["event_types"].([]any)
	if len(events) != 1 || events[0] != "message.received" {
		t.Errorf("event_types = %v", got["event_types"])
	}
	assets, _ := got["asset_external_ids"].([]any)
	if len(assets) != 1 || assets[0] != "111" {
		t.Errorf("asset_external_ids = %v", got["asset_external_ids"])
	}
}

// Canonical cross-implementation parity vector (lidmo-bsp, -wp, -mautic, -chatwoot).
const (
	vectorSecret = "whsec_test_relay"
	vectorT      = 1735000000
	vectorBody   = `{"id":"evt_test_001","type":"message.status"}`
	vectorV1     = "1a4ce459486606d12395c6a442cc8023860c93925fc978ba3198edbd93db3476"
)

func relayV1(secret, t string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(t + "." + string(body)))
	return hex.EncodeToString(m.Sum(nil))
}

func TestVerifyRelaySignature(t *testing.T) {
	const good = "t=1735000000,v1=" + vectorV1
	now := time.Unix(vectorT, 0)
	// signed builds a header whose MAC is correct for raw, so that only the
	// rule under test can reject it.
	signed := func(raw string) string {
		return "t=" + raw + ",v1=" + relayV1(vectorSecret, raw, []byte(vectorBody))
	}

	tests := []struct {
		name   string
		secret string
		header string
		body   string
		now    time.Time
		want   bool
	}{
		{"parity vector", vectorSecret, good, vectorBody, now, true},
		{"age at limit", vectorSecret, good, vectorBody, now.Add(300 * time.Second), true},
		{"skew at limit", vectorSecret, good, vectorBody, now.Add(-300 * time.Second), true},
		{"stale", vectorSecret, good, vectorBody, now.Add(301 * time.Second), false},
		{"future", vectorSecret, good, vectorBody, now.Add(-301 * time.Second), false},
		{"unknown key ignored", vectorSecret, good + ",v2=abc", vectorBody, now, true},
		{"duplicate unknown key ignored", vectorSecret, good + ",x=1,x=2", vectorBody, now, true},
		{"spaces trimmed", vectorSecret, " t = 1735000000 , v1 = " + vectorV1 + " ", vectorBody, now, true},
		{"reversed order", vectorSecret, "v1=" + vectorV1 + ",t=1735000000", vectorBody, now, true},
		{"empty header", vectorSecret, "", vectorBody, now, false},
		{"empty secret", "", "t=1735000000,v1=" + relayV1("", "1735000000", []byte(vectorBody)), vectorBody, now, false},
		{"missing v1", vectorSecret, "t=1735000000", vectorBody, now, false},
		{"empty v1", vectorSecret, "t=1735000000,v1=", vectorBody, now, false},
		{"missing t", vectorSecret, "v1=" + vectorV1, vectorBody, now, false},
		{"duplicate t", vectorSecret, "t=1735000000," + good, vectorBody, now, false},
		{"duplicate v1", vectorSecret, good + ",v1=" + vectorV1, vectorBody, now, false},
		{"tampered body", vectorSecret, good, "tampered", now, false},
		{"wrong secret", "other", good, vectorBody, now, false},
		{"leading zero is not canonical", vectorSecret, "t=01735000000,v1=" + vectorV1, vectorBody, now, false},
		{"raw t is signed", vectorSecret, signed("01735000000"), vectorBody, now, true},
		{"sha256 prefix", vectorSecret, "t=1735000000,v1=sha256=" + vectorV1, vectorBody, now, false},
		{"uppercase hex", vectorSecret, "t=1735000000,v1=" + strings.ToUpper(vectorV1), vectorBody, now, false},
		{"trailing newline in t", vectorSecret, signed("1735000000\n"), vectorBody, now, false},
		{"tab not trimmed", vectorSecret, signed("\t1735000000"), vectorBody, now, false},
		{"signed t", vectorSecret, signed("+1735000000"), vectorBody, now, false},
		{"t over 12 digits", vectorSecret, signed("0001735000000"), vectorBody, now, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := VerifyRelaySignature(tc.secret, tc.header, []byte(tc.body), tc.now); got != tc.want {
				t.Errorf("VerifyRelaySignature(%q) = %v, want %v", tc.header, got, tc.want)
			}
		})
	}
}
