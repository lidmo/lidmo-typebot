// Package bridge drives one relay message.received through the Typebot flow and
// sends the bot's reply back over WhatsApp. HandleReceived assumes it is invoked
// serially per phone (the worker guarantees this).
package bridge

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/lidmo/lidmo-typebot/internal/lidmo"
	"github.com/lidmo/lidmo-typebot/internal/store"
	"github.com/lidmo/lidmo-typebot/internal/translate"
	"github.com/lidmo/lidmo-typebot/internal/typebot"
)

type botClient interface {
	StartChat(ctx context.Context, r typebot.StartChatRequest) (typebot.ChatResponse, error)
	ContinueChat(ctx context.Context, sessionID, message string) (typebot.ChatResponse, error)
}

type sender interface {
	SendMessage(ctx context.Context, m lidmo.SendRequest) error
}

// Bridge holds the collaborators for the inbound flow.
type Bridge struct {
	bot       botClient
	sender    sender
	store     *store.Store
	prefill   map[string]string // contact attribute -> Typebot flow variable name
	assetFrom string
	log       *slog.Logger
}

// New builds a Bridge. A nil logger discards logs.
func New(bot botClient, snd sender, st *store.Store, prefill map[string]string, assetFrom string, log *slog.Logger) *Bridge {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Bridge{bot: bot, sender: snd, store: st, prefill: prefill, assetFrom: assetFrom, log: log}
}

// HandleReceived processes one inbound message end to end.
func (b *Bridge) HandleReceived(ctx context.Context, d ReceivedData) error {
	// 1. Dedup re-check (under the worker's per-phone lock).
	done, err := b.store.IsEventProcessed(d.EventID)
	if err != nil {
		return fmt.Errorf("dedup check: %w", err)
	}
	if done {
		return nil
	}

	// 2. Types that never advance the flow.
	switch d.Type {
	case TypeReaction, TypeSystem, TypeUnsupported:
		return b.store.MarkEventProcessed(d.EventID)
	}

	// 3. Message fed to Typebot.
	msg := b.fedMessage(d)

	// 4. Resolve session: startChat when none, forced (request_welcome), or gone.
	forceStart := d.Type == TypeRequestWelcome
	sessionID, found, err := b.store.Session(d.From)
	if err != nil {
		return fmt.Errorf("session lookup: %w", err)
	}

	var resp typebot.ChatResponse
	if found && !forceStart {
		resp, err = b.bot.ContinueChat(ctx, sessionID, msg)
		if typebot.IsSessionGone(err) {
			resp, err = b.startChat(ctx, msg, d)
		}
	} else {
		resp, err = b.startChat(ctx, msg, d)
	}
	if err != nil {
		return fmt.Errorf("typebot: %w", err)
	}

	// 5. Translate the turn.
	sreqs, terr := translate.Translate(resp)
	if terr != nil {
		// Cannot render this turn (e.g. >10 choices). The flow already advanced;
		// persist and mark so a redelivery does not advance it again.
		b.log.Warn("cannot translate typebot turn", "from", d.From, "error", terr)
		return b.persist(d, resp)
	}

	// 6. The Typebot flow has already advanced. Record the choice id->label map,
	// then persist the session and mark the event processed BEFORE sending, so a
	// redelivery of this event never advances the flow twice (the anti-goal).
	// Outbound sends are therefore best-effort: a send failure drops that bubble
	// (there is no reliable relay redelivery after the 2xx ack).
	b.rememberChoices(d.From, resp, sreqs)
	if err := b.persist(d, resp); err != nil {
		return err
	}

	// 7. Best-effort send of the bot reply, in order.
	for i, s := range sreqs {
		s.From = b.assetFrom
		s.To = d.From
		s.ClientReference = fmt.Sprintf("lidmo-typebot:%s:%d", d.ProviderMessageID, i)
		if err := b.sender.SendMessage(ctx, s); err != nil {
			if lidmo.IsSuspended(err) {
				b.log.Warn("tenant suspended; dropping outbound", "from", d.From)
			} else {
				b.log.Warn("outbound send failed; dropped (best-effort)", "from", d.From, "error", err)
			}
			return nil
		}
	}
	return nil
}

// rememberChoices stores the option-id -> full-label map when the turn rendered
// an interactive choice, so a later reply (whose WhatsApp title is truncated)
// can be resolved back to the exact Typebot label. Cleared otherwise.
func (b *Bridge) rememberChoices(phone string, resp typebot.ChatResponse, sreqs []lidmo.SendRequest) {
	var inter *lidmo.Interactive
	for i := range sreqs {
		if sreqs[i].Type == "interactive" {
			inter = sreqs[i].Interactive
			break
		}
	}
	if inter == nil || resp.Input == nil {
		_ = b.store.ClearChoices(phone)
		return
	}
	m := make(map[string]string)
	switch inter.Kind {
	case "button":
		for i, btn := range inter.Buttons {
			if i < len(resp.Input.Items) {
				m[btn.ID] = resp.Input.Items[i].Label
			}
		}
	case "list":
		if len(inter.Sections) > 0 {
			for i, row := range inter.Sections[0].Rows {
				if i < len(resp.Input.Items) {
					m[row.ID] = resp.Input.Items[i].Label
				}
			}
		}
	}
	if len(m) == 0 {
		_ = b.store.ClearChoices(phone)
		return
	}
	_ = b.store.SetChoices(phone, m)
}

// persist stores the new session (or clears it at flow end) and marks the event.
func (b *Bridge) persist(d ReceivedData, resp typebot.ChatResponse) error {
	if resp.SessionID != "" {
		if err := b.store.SetSession(d.From, resp.SessionID); err != nil {
			return fmt.Errorf("set session: %w", err)
		}
	}
	if resp.Input == nil {
		if err := b.store.ClearSession(d.From); err != nil {
			return fmt.Errorf("clear session: %w", err)
		}
	}
	return b.store.MarkEventProcessed(d.EventID)
}

func (b *Bridge) startChat(ctx context.Context, msg string, d ReceivedData) (typebot.ChatResponse, error) {
	return b.bot.StartChat(ctx, typebot.StartChatRequest{
		Message:            msg,
		PrefilledVariables: b.prefilled(d),
	})
}

func (b *Bridge) prefilled(d ReceivedData) map[string]string {
	if len(b.prefill) == 0 {
		return nil
	}
	out := make(map[string]string, len(b.prefill))
	for attr, flowVar := range b.prefill {
		if v := attrValue(attr, d); v != "" {
			out[flowVar] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func attrValue(attr string, d ReceivedData) string {
	switch attr {
	case "phone":
		return d.From
	case "name":
		return d.ContactName
	default:
		return ""
	}
}

// fedMessage decides the string handed to Typebot for this inbound.
func (b *Bridge) fedMessage(d ReceivedData) string {
	// Interactive reply: resolve the (possibly truncated) option back to the
	// exact Typebot label via the stored id map; fall back to the title.
	if d.ReplyID != "" {
		if m, err := b.store.Choices(d.From); err == nil {
			if full, ok := m[d.ReplyID]; ok && full != "" {
				return full
			}
		}
	}
	if d.ReplyTitle != "" { // button/list reply: match by title (§6.2)
		return d.ReplyTitle
	}
	if d.Type == TypeRequestWelcome {
		return ""
	}
	if d.Text != "" {
		return d.Text
	}
	switch d.Type {
	case TypeImage, TypeAudio, TypeVideo, TypeDocument, TypeSticker,
		TypeLocation, TypeContacts, TypeOrder:
		if d.Caption != "" {
			return d.Caption
		}
		return typeMarker(d.Type)
	}
	return d.Text
}

func typeMarker(t string) string {
	switch t {
	case TypeImage:
		return "[imagem]"
	case TypeAudio:
		return "[áudio]"
	case TypeVideo:
		return "[vídeo]"
	case TypeDocument:
		return "[documento]"
	case TypeSticker:
		return "[figurinha]"
	case TypeLocation:
		return "[localização]"
	case TypeContacts:
		return "[contato]"
	case TypeOrder:
		return "[pedido]"
	default:
		return "[mensagem]"
	}
}
