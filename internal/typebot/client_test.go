package typebot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	tbToken    = "tok_tb"
	tbPublicID = "my-flow"
)

func newServerClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, tbPublicID, tbToken, srv.Client())
}

func TestStartChat_PostsPublicIDMessagePrefillAndMarkdownFormat_ReturnsSessionAndMessages(t *testing.T) {
	var body map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/typebots/"+tbPublicID+"/startChat" {
			t.Errorf("method/path = %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"sessionId":"sess-1","messages":[{"type":"text","content":{"markdown":"Olá"}}]}`))
	})
	resp, err := c.StartChat(context.Background(), StartChatRequest{
		Message:            "oi",
		PrefilledVariables: map[string]string{"wa_phone": "5511"},
	})
	if err != nil {
		t.Fatalf("StartChat: %v", err)
	}
	if body["message"] != "oi" {
		t.Errorf("message = %v", body["message"])
	}
	if body["textBubbleContentFormat"] != "markdown" {
		t.Errorf("textBubbleContentFormat = %v", body["textBubbleContentFormat"])
	}
	pv, _ := body["prefilledVariables"].(map[string]any)
	if pv["wa_phone"] != "5511" {
		t.Errorf("prefilledVariables = %v", body["prefilledVariables"])
	}
	if resp.SessionID != "sess-1" {
		t.Errorf("SessionID = %q", resp.SessionID)
	}
	if len(resp.Messages) != 1 || resp.Messages[0].Type != "text" || resp.Messages[0].Text != "Olá" {
		t.Errorf("messages = %+v", resp.Messages)
	}
}

func TestStartChat_OmitsPrefillWhenEmpty(t *testing.T) {
	var body map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"sessionId":"s","messages":[]}`))
	})
	_, err := c.StartChat(context.Background(), StartChatRequest{Message: "oi"})
	if err != nil {
		t.Fatalf("StartChat: %v", err)
	}
	if _, present := body["prefilledVariables"]; present {
		t.Errorf("prefilledVariables should be omitted, got %v", body["prefilledVariables"])
	}
}

func TestContinueChat_PostsMessage_ReturnsMessagesAndInput(t *testing.T) {
	var body map[string]any
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/sessions/sess-1/continueChat" {
			t.Errorf("method/path = %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"sessionId":"sess-1","messages":[{"type":"text","content":{"markdown":"Escolha"}}],"input":{"type":"choice input","items":[{"id":"i1","content":"A"},{"id":"i2","content":"B"}]}}`))
	})
	resp, err := c.ContinueChat(context.Background(), "sess-1", "A")
	if err != nil {
		t.Fatalf("ContinueChat: %v", err)
	}
	if body["message"] != "A" {
		t.Errorf("message = %v", body["message"])
	}
	if resp.Input == nil || resp.Input.Type != "choice input" {
		t.Fatalf("input = %+v", resp.Input)
	}
	if len(resp.Input.Items) != 2 || resp.Input.Items[0].ID != "i1" || resp.Input.Items[0].Label != "A" {
		t.Errorf("items = %+v", resp.Input.Items)
	}
}

func TestContinueChat_404_ReturnsIsSessionGoneTrue(t *testing.T) {
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := c.ContinueChat(context.Background(), "gone", "x")
	if err == nil || !IsSessionGone(err) {
		t.Fatalf("IsSessionGone = false, err = %v", err)
	}
}

func TestClient_SetsBearerToken(t *testing.T) {
	seen := map[string]bool{}
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+tbToken {
			seen[r.URL.Path] = true
		}
		_, _ = w.Write([]byte(`{"sessionId":"s","messages":[]}`))
	})
	_, _ = c.StartChat(context.Background(), StartChatRequest{Message: "a"})
	_, _ = c.ContinueChat(context.Background(), "s", "b")
	if !seen["/api/v1/typebots/"+tbPublicID+"/startChat"] || !seen["/api/v1/sessions/s/continueChat"] {
		t.Errorf("bearer token missing on some call: %v", seen)
	}
}

func TestParse_ImageBubbleAndRichTextFallback(t *testing.T) {
	c := newServerClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"s","messages":[
			{"type":"text","content":{"richText":[{"children":[{"text":"Hello "},{"text":"world"}]}]}},
			{"type":"image","content":{"url":"https://cdn.test/p.png"}}
		]}`))
	})
	resp, err := c.StartChat(context.Background(), StartChatRequest{})
	if err != nil {
		t.Fatalf("StartChat: %v", err)
	}
	if len(resp.Messages) != 2 {
		t.Fatalf("messages len = %d", len(resp.Messages))
	}
	if resp.Messages[0].Type != "text" || !strings.Contains(resp.Messages[0].Text, "Hello") || !strings.Contains(resp.Messages[0].Text, "world") {
		t.Errorf("richText flatten = %+v", resp.Messages[0])
	}
	if resp.Messages[1].Type != "image" || resp.Messages[1].URL != "https://cdn.test/p.png" {
		t.Errorf("image = %+v", resp.Messages[1])
	}
}
