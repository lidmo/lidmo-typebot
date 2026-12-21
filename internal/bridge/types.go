package bridge

import (
	"encoding/json"
	"time"
)

// Inbound relay message types.
const (
	TypeText           = "text"
	TypeImage          = "image"
	TypeAudio          = "audio"
	TypeVideo          = "video"
	TypeDocument       = "document"
	TypeSticker        = "sticker"
	TypeReaction       = "reaction"
	TypeSystem         = "system"
	TypeUnsupported    = "unsupported"
	TypeLocation       = "location"
	TypeContacts       = "contacts"
	TypeOrder          = "order"
	TypeRequestWelcome = "request_welcome"
)

// ReceivedData is one relay message.received payload. EventID comes from the
// envelope; the rest from its `data` object (mirrors lidmo-bsp
// internal/application/relay.go receivedData).
type ReceivedData struct {
	EventID           string    `json:"-"`
	ProviderMessageID string    `json:"provider_message_id"`
	From              string    `json:"from"`
	To                string    `json:"to"`
	Type              string    `json:"type"`
	Text              string    `json:"text,omitempty"`
	MediaURL          string    `json:"media_url,omitempty"`
	Caption           string    `json:"caption,omitempty"`
	ContactName       string    `json:"contact_name,omitempty"`
	ReplyID           string    `json:"reply_id,omitempty"`
	ReplyTitle        string    `json:"reply_title,omitempty"`
	Timestamp         time.Time `json:"timestamp"`
}

// ParseReceived parses a relay webhook envelope ({id, type, data}). It returns
// (data, true) only for a message.received event; otherwise (zero, false).
func ParseReceived(body []byte) (ReceivedData, bool) {
	var env struct {
		ID   string          `json:"id"`
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return ReceivedData{}, false
	}
	if env.Type != "message.received" {
		return ReceivedData{}, false
	}
	var d ReceivedData
	if err := json.Unmarshal(env.Data, &d); err != nil {
		return ReceivedData{}, false
	}
	d.EventID = env.ID
	return d, true
}
