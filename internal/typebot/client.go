// Package typebot is a minimal client for the Typebot chat HTTP API
// (startChat / continueChat).
package typebot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxJSONResponse = 4 << 20
	callTimeout     = 15 * time.Second
)

// HTTPError is a non-2xx Typebot response.
type HTTPError struct{ Status int }

func (e *HTTPError) Error() string { return fmt.Sprintf("typebot: unexpected status %d", e.Status) }

// IsSessionGone reports whether err means the session expired or is invalid
// (HTTP 404). The caller should restart the flow with StartChat.
func IsSessionGone(err error) bool {
	var he *HTTPError
	return errors.As(err, &he) && he.Status == http.StatusNotFound
}

// StartChatRequest is the input to StartChat. textBubbleContentFormat is always
// sent as "markdown" by the client.
type StartChatRequest struct {
	Message            string            // the customer's first text (may be "")
	PrefilledVariables map[string]string // may be nil/empty
}

// ChatResponse is the normalized result of a startChat/continueChat turn.
type ChatResponse struct {
	SessionID string
	Messages  []Message
	Input     *Input
}

// Message is a single bot bubble.
type Message struct {
	Type string // "text" | "image"
	Text string // when Type=="text" (markdown or flattened richText)
	URL  string // when Type=="image"
}

// Input is the awaited user input for the turn, if any.
type Input struct {
	Type  string       // "choice input" | "text input" | ...
	Items []ChoiceItem // choice options (empty for free-text input)
}

// ChoiceItem is one option of a choice input.
type ChoiceItem struct {
	ID    string
	Label string
}

// Client talks to a Typebot host with a bearer API token.
type Client struct {
	base     string
	publicID string
	token    string
	httpc    *http.Client
}

// NewClient builds a client. A nil httpc uses http.DefaultClient.
func NewClient(baseURL, publicID, apiToken string, httpc *http.Client) *Client {
	if httpc == nil {
		httpc = http.DefaultClient
	}
	return &Client{base: strings.TrimRight(baseURL, "/"), publicID: publicID, token: apiToken, httpc: httpc}
}

// StartChat begins a session. textBubbleContentFormat is forced to "markdown".
func (c *Client) StartChat(ctx context.Context, r StartChatRequest) (ChatResponse, error) {
	in := map[string]any{"textBubbleContentFormat": "markdown"}
	if r.Message != "" {
		in["message"] = r.Message
	}
	if len(r.PrefilledVariables) > 0 {
		in["prefilledVariables"] = r.PrefilledVariables
	}
	return c.post(ctx, "/api/v1/typebots/"+url.PathEscape(c.publicID)+"/startChat", in)
}

// ContinueChat sends a reply to an ongoing session.
func (c *Client) ContinueChat(ctx context.Context, sessionID, message string) (ChatResponse, error) {
	return c.post(ctx, "/api/v1/sessions/"+url.PathEscape(sessionID)+"/continueChat", map[string]any{"message": message})
}

func (c *Client) post(ctx context.Context, path string, in any) (ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	b, err := json.Marshal(in)
	if err != nil {
		return ChatResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(b))
	if err != nil {
		return ChatResponse{}, errors.New("typebot: build request failed")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpc.Do(req)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("typebot: transport error: %w", unwrapCtx(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return ChatResponse{}, &HTTPError{Status: resp.StatusCode}
	}
	var raw rawResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONResponse)).Decode(&raw); err != nil {
		return ChatResponse{}, fmt.Errorf("typebot: decode response: %w", err)
	}
	return raw.normalize(), nil
}

func unwrapCtx(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// --- wire shapes (B-INPUT-SHAPE: pinned to documented Typebot shape; verify at
// first onboarding against the self-host version) ---

type rawResponse struct {
	SessionID string       `json:"sessionId"`
	Messages  []rawMessage `json:"messages"`
	Input     *rawInput    `json:"input"`
}

type rawMessage struct {
	Type    string     `json:"type"`
	Content rawContent `json:"content"`
}

type rawContent struct {
	Markdown string     `json:"markdown"`
	URL      string     `json:"url"`
	RichText []richNode `json:"richText"`
}

type richNode struct {
	Text     string     `json:"text"`
	Children []richNode `json:"children"`
}

type rawInput struct {
	Type  string    `json:"type"`
	Items []rawItem `json:"items"`
}

type rawItem struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

func (r rawResponse) normalize() ChatResponse {
	out := ChatResponse{SessionID: r.SessionID}
	for _, m := range r.Messages {
		switch m.Type {
		case "image", "video", "audio":
			out.Messages = append(out.Messages, Message{Type: m.Type, URL: m.Content.URL})
		default: // text and any other type fall back to text
			out.Messages = append(out.Messages, Message{Type: "text", Text: m.Content.text()})
		}
	}
	if r.Input != nil {
		in := &Input{Type: r.Input.Type}
		for _, it := range r.Input.Items {
			in.Items = append(in.Items, ChoiceItem{ID: it.ID, Label: it.Content})
		}
		out.Input = in
	}
	return out
}

// text returns the markdown form when present, else the flattened richText.
func (c rawContent) text() string {
	if c.Markdown != "" {
		return c.Markdown
	}
	var sb strings.Builder
	flatten(&sb, c.RichText)
	return strings.TrimSpace(sb.String())
}

func flatten(sb *strings.Builder, nodes []richNode) {
	for _, n := range nodes {
		sb.WriteString(n.Text)
		flatten(sb, n.Children)
	}
}
