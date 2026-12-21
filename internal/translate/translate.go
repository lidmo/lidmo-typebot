// Package translate maps a Typebot chat turn (messages + input) to the ordered
// WhatsApp sends the lidmo-bsp API accepts.
package translate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lidmo/lidmo-typebot/internal/lidmo"
	"github.com/lidmo/lidmo-typebot/internal/typebot"
)

// ErrTooManyChoices is returned when a choice input has more than 10 options
// (the WhatsApp list ceiling). v1 does not paginate; the flow author splits.
var ErrTooManyChoices = errors.New("translate: choice input has more than 10 options")

const (
	maxButtonTitleRunes = 20
	maxRowTitleRunes    = 24
	defaultBody         = "Selecione uma opção"
	listButtonText      = "Ver opções"
)

// Translate converts a Typebot turn into ordered lidmo.SendRequest values. The
// caller fills From/To/ClientReference. Consecutive text bubbles are coalesced;
// a choice input becomes one interactive send whose Body is the immediately
// preceding text bubble (consumed, not re-sent).
func Translate(resp typebot.ChatResponse) ([]lidmo.SendRequest, error) {
	sends := coalesce(resp.Messages)

	if resp.Input == nil || len(resp.Input.Items) == 0 {
		// text input or no input: just the message sends.
		return sends, nil
	}

	items := resp.Input.Items
	if len(items) > 10 {
		return nil, ErrTooManyChoices
	}

	// Body: consume the immediately preceding text send if present.
	body := defaultBody
	if n := len(sends); n > 0 && sends[n-1].Type == "text" {
		body = sends[n-1].Text
		sends = sends[:n-1]
	}

	inter := &lidmo.Interactive{Body: body}
	if len(items) <= 3 {
		inter.Kind = "button"
		for _, it := range items {
			inter.Buttons = append(inter.Buttons, lidmo.Button{
				ID:    genID(len(inter.Buttons)),
				Title: truncRunes(it.Label, maxButtonTitleRunes),
			})
		}
	} else {
		inter.Kind = "list"
		inter.ButtonText = listButtonText
		rows := make([]lidmo.Row, 0, len(items))
		for i, it := range items {
			rows = append(rows, lidmo.Row{
				ID:    genID(i),
				Title: truncRunes(it.Label, maxRowTitleRunes),
			})
		}
		inter.Sections = []lidmo.Section{{Rows: rows}}
	}

	sends = append(sends, lidmo.SendRequest{Type: "interactive", Interactive: inter})
	return sends, nil
}

// coalesce walks messages, joining consecutive text bubbles into one text send
// (newline-joined) and passing image/media bubbles through as media sends.
func coalesce(msgs []typebot.Message) []lidmo.SendRequest {
	var out []lidmo.SendRequest
	var buf []string
	flush := func() {
		if len(buf) > 0 {
			out = append(out, lidmo.SendRequest{Type: "text", Text: strings.Join(buf, "\n")})
			buf = nil
		}
	}
	for _, m := range msgs {
		switch m.Type {
		case "image", "video", "audio":
			flush()
			out = append(out, lidmo.SendRequest{
				Type:  m.Type,
				Media: &lidmo.MediaRef{Kind: m.Type, Link: m.URL},
			})
		default: // text (and text-fallback types)
			if m.Text != "" {
				buf = append(buf, m.Text)
			}
		}
	}
	flush()
	return out
}

func genID(i int) string { return fmt.Sprintf("opt-%d", i) }

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
