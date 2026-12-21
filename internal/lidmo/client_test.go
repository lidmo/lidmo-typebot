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

func TestVerifyRelaySignature_AcceptsValid_RejectsTamperedAndEmpty(t *testing.T) {
	secret := "s3cr3t"
	body := []byte(`{"event":"message.received"}`)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	valid := "sha256=" + hex.EncodeToString(m.Sum(nil))

	if !VerifyRelaySignature(secret, valid, body) {
		t.Error("valid signature rejected")
	}
	if VerifyRelaySignature(secret, valid, []byte("tampered")) {
		t.Error("tampered body accepted")
	}
	if VerifyRelaySignature(secret, "", body) {
		t.Error("empty header accepted")
	}
	if VerifyRelaySignature(secret, "sha256=", body) {
		t.Error("empty hex accepted")
	}
}
