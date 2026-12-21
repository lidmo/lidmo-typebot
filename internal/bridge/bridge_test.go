package bridge

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lidmo/lidmo-typebot/internal/lidmo"
	"github.com/lidmo/lidmo-typebot/internal/store"
	"github.com/lidmo/lidmo-typebot/internal/typebot"
)

type fakeBot struct {
	startCalls   int
	contCalls    int
	lastStartReq typebot.StartChatRequest
	lastContSess string
	lastContMsg  string
	startResp    typebot.ChatResponse
	contResp     typebot.ChatResponse
	startErr     error
	contErr      error
}

func (f *fakeBot) StartChat(_ context.Context, r typebot.StartChatRequest) (typebot.ChatResponse, error) {
	f.startCalls++
	f.lastStartReq = r
	return f.startResp, f.startErr
}

func (f *fakeBot) ContinueChat(_ context.Context, sessionID, message string) (typebot.ChatResponse, error) {
	f.contCalls++
	f.lastContSess = sessionID
	f.lastContMsg = message
	return f.contResp, f.contErr
}

type fakeSender struct {
	sends []lidmo.SendRequest
	err   error
}

func (f *fakeSender) SendMessage(_ context.Context, s lidmo.SendRequest) error {
	if f.err != nil {
		return f.err
	}
	f.sends = append(f.sends, s)
	return nil
}

func newBridge(t *testing.T, bot *fakeBot, snd *fakeSender) (*Bridge, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	b := New(bot, snd, st, map[string]string{"phone": "wa_phone", "name": "wa_name"}, "ASSET1", nil)
	return b, st
}

func withInput(r typebot.ChatResponse) typebot.ChatResponse {
	r.Input = &typebot.Input{Type: "text input"}
	return r
}

func TestHandleReceived_FirstMessage_StartsChatWithTextAndPrefill_SendsBotReply(t *testing.T) {
	bot := &fakeBot{startResp: withInput(typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "Oi"}}})}
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e1", ProviderMessageID: "p1", From: "5511", ContactName: "Ana", Type: TypeText, Text: "olá"})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if bot.startCalls != 1 || bot.lastStartReq.Message != "olá" {
		t.Errorf("start calls/msg = %d %q", bot.startCalls, bot.lastStartReq.Message)
	}
	if bot.lastStartReq.PrefilledVariables["wa_phone"] != "5511" || bot.lastStartReq.PrefilledVariables["wa_name"] != "Ana" {
		t.Errorf("prefill = %v", bot.lastStartReq.PrefilledVariables)
	}
	if len(snd.sends) != 1 || snd.sends[0].Text != "Oi" || snd.sends[0].From != "ASSET1" || snd.sends[0].To != "5511" {
		t.Errorf("sends = %+v", snd.sends)
	}
	if snd.sends[0].ClientReference != "lidmo-typebot:p1:0" {
		t.Errorf("client_reference = %q", snd.sends[0].ClientReference)
	}
	if id, found, _ := st.Session("5511"); !found || id != "s1" {
		t.Errorf("session = %q found=%v", id, found)
	}
	if done, _ := st.IsEventProcessed("e1"); !done {
		t.Error("event not marked processed")
	}
}

func TestHandleReceived_ExistingSession_ContinuesChat(t *testing.T) {
	bot := &fakeBot{contResp: withInput(typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "ok"}}})}
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e2", ProviderMessageID: "p2", From: "5511", Type: TypeText, Text: "continua"})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if bot.contCalls != 1 || bot.startCalls != 0 || bot.lastContSess != "s1" || bot.lastContMsg != "continua" {
		t.Errorf("continue calls=%d start=%d sess=%q msg=%q", bot.contCalls, bot.startCalls, bot.lastContSess, bot.lastContMsg)
	}
}

func TestHandleReceived_SessionGone_RestartsWithStartChat(t *testing.T) {
	bot := &fakeBot{
		contErr:   &typebot.HTTPError{Status: 404},
		startResp: withInput(typebot.ChatResponse{SessionID: "s2", Messages: []typebot.Message{{Type: "text", Text: "novo"}}}),
	}
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "old")

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e3", ProviderMessageID: "p3", From: "5511", Type: TypeText, Text: "oi"})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if bot.contCalls != 1 || bot.startCalls != 1 {
		t.Errorf("cont=%d start=%d", bot.contCalls, bot.startCalls)
	}
	if id, found, _ := st.Session("5511"); !found || id != "s2" {
		t.Errorf("session = %q found=%v, want s2", id, found)
	}
}

func TestHandleReceived_NoInputInResponse_ClearsSession(t *testing.T) {
	bot := &fakeBot{contResp: typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "fim"}}}} // Input nil
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e4", ProviderMessageID: "p4", From: "5511", Type: TypeText, Text: "tchau"})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if _, found, _ := st.Session("5511"); found {
		t.Error("session should be cleared (D-END)")
	}
}

func TestHandleReceived_ButtonReply_SendsReplyTitleAsContinueMessage(t *testing.T) {
	bot := &fakeBot{contResp: withInput(typebot.ChatResponse{SessionID: "s1"})}
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e5", ProviderMessageID: "p5", From: "5511", Type: "interactive", ReplyID: "opt-0", ReplyTitle: "Sim"})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if bot.lastContMsg != "Sim" {
		t.Errorf("continue msg = %q, want ReplyTitle 'Sim'", bot.lastContMsg)
	}
}

func TestHandleReceived_DuplicateEventID_AdvancesFlowOnce(t *testing.T) {
	bot := &fakeBot{contResp: withInput(typebot.ChatResponse{SessionID: "s1"})}
	snd := &fakeSender{}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")
	d := ReceivedData{EventID: "dup", ProviderMessageID: "p6", From: "5511", Type: TypeText, Text: "x"}

	_ = b.HandleReceived(context.Background(), d)
	_ = b.HandleReceived(context.Background(), d)
	if bot.contCalls != 1 {
		t.Errorf("continue calls = %d, want 1 (dedup)", bot.contCalls)
	}
}

func TestHandleReceived_SendFailure_MarksAfterAdvance_NoDoubleAdvance(t *testing.T) {
	// The Typebot flow is mutated by ContinueChat before the WhatsApp send. The
	// event is marked right after the flow advances, so a send failure drops the
	// bubble best-effort and a redelivery never advances the flow a second time.
	bot := &fakeBot{contResp: withInput(typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "r"}}})}
	snd := &fakeSender{err: &lidmo.HTTPError{Status: 500}}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")
	d := ReceivedData{EventID: "e7", ProviderMessageID: "p7", From: "5511", Type: TypeText, Text: "x"}

	if err := b.HandleReceived(context.Background(), d); err != nil {
		t.Fatalf("best-effort send failure must not error the worker: %v", err)
	}
	if done, _ := st.IsEventProcessed("e7"); !done {
		t.Fatal("event must be marked after the flow advanced")
	}
	// A redelivery of the same event must NOT advance the flow again.
	snd.err = nil
	if err := b.HandleReceived(context.Background(), d); err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if bot.contCalls != 1 {
		t.Errorf("ContinueChat calls = %d, want 1 (no double advance)", bot.contCalls)
	}
}

func TestHandleReceived_SkipsReactionAndSystem(t *testing.T) {
	for _, typ := range []string{TypeReaction, TypeSystem, TypeUnsupported} {
		bot := &fakeBot{}
		snd := &fakeSender{}
		b, st := newBridge(t, bot, snd)
		d := ReceivedData{EventID: "e-" + typ, ProviderMessageID: "p-" + typ, From: "5511", Type: typ}
		if err := b.HandleReceived(context.Background(), d); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if bot.startCalls != 0 || bot.contCalls != 0 || len(snd.sends) != 0 {
			t.Errorf("%s: advanced flow (start=%d cont=%d sends=%d)", typ, bot.startCalls, bot.contCalls, len(snd.sends))
		}
		if done, _ := st.IsEventProcessed(d.EventID); !done {
			t.Errorf("%s: event not marked", typ)
		}
	}
}

func TestHandleReceived_RequestWelcome_StartsChat(t *testing.T) {
	bot := &fakeBot{startResp: withInput(typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "Bem-vindo"}}})}
	snd := &fakeSender{}
	b, _ := newBridge(t, bot, snd)

	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "e8", ProviderMessageID: "p8", From: "5511", Type: TypeRequestWelcome})
	if err != nil {
		t.Fatalf("HandleReceived: %v", err)
	}
	if bot.startCalls != 1 || bot.lastStartReq.Message != "" {
		t.Errorf("start=%d msg=%q (want empty)", bot.startCalls, bot.lastStartReq.Message)
	}
}

func TestHandleReceived_InboundMedia_SendsCaptionOrMarkerAsText(t *testing.T) {
	// with caption
	bot := &fakeBot{startResp: withInput(typebot.ChatResponse{SessionID: "s1"})}
	b, _ := newBridge(t, bot, &fakeSender{})
	_ = b.HandleReceived(context.Background(), ReceivedData{EventID: "e9", ProviderMessageID: "p9", From: "5511", Type: TypeImage, Caption: "minha foto", MediaURL: "/v1/media/x"})
	if bot.lastStartReq.Message != "minha foto" {
		t.Errorf("caption fed = %q", bot.lastStartReq.Message)
	}
	// without caption → non-empty type marker
	bot2 := &fakeBot{startResp: withInput(typebot.ChatResponse{SessionID: "s1"})}
	b2, _ := newBridge(t, bot2, &fakeSender{})
	_ = b2.HandleReceived(context.Background(), ReceivedData{EventID: "e10", ProviderMessageID: "p10", From: "5522", Type: TypeAudio, MediaURL: "/v1/media/y"})
	if bot2.lastStartReq.Message == "" {
		t.Error("expected a non-empty type marker for media without caption")
	}
}

func TestHandleReceived_SuspendedTenantOnSend_MarkedNoCrashNoDoubleAdvance(t *testing.T) {
	bot := &fakeBot{contResp: withInput(typebot.ChatResponse{SessionID: "s1", Messages: []typebot.Message{{Type: "text", Text: "r"}}})}
	snd := &fakeSender{err: &lidmo.HTTPError{Status: 402}}
	b, st := newBridge(t, bot, snd)
	_ = st.SetSession("5511", "s1")
	d := ReceivedData{EventID: "e11", ProviderMessageID: "p11", From: "5511", Type: TypeText, Text: "x"}

	if err := b.HandleReceived(context.Background(), d); err != nil {
		t.Fatalf("suspended should not error the worker, got %v", err)
	}
	if done, _ := st.IsEventProcessed("e11"); !done {
		t.Error("event should be marked (flow advanced); prevents infinite re-advance")
	}
	_ = b.HandleReceived(context.Background(), d) // duplicate must not re-advance
	if bot.contCalls != 1 {
		t.Errorf("ContinueChat calls = %d, want 1", bot.contCalls)
	}
}

func TestHandleReceived_LongChoiceLabel_ReplyFeedsFullLabel(t *testing.T) {
	const full = "Quero falar com um atendente humano agora" // > 20 runes

	// Turn 1: Typebot renders a choice whose label exceeds the WhatsApp button
	// limit; the bridge stores the generated option-id -> full-label map.
	bot := &fakeBot{contResp: typebot.ChatResponse{
		SessionID: "s1",
		Input: &typebot.Input{Type: "choice input", Items: []typebot.ChoiceItem{
			{ID: "tb1", Label: full}, {ID: "tb2", Label: "Outra coisa"},
		}},
	}}
	b, st := newBridge(t, bot, &fakeSender{})
	_ = st.SetSession("5511", "s1")
	if err := b.HandleReceived(context.Background(), ReceivedData{EventID: "c1", ProviderMessageID: "pc1", From: "5511", Type: TypeText, Text: "menu"}); err != nil {
		t.Fatalf("turn1: %v", err)
	}

	// Turn 2: the reply echoes our generated id and a truncated title. The full
	// label (not the truncated title) must be fed to continueChat.
	err := b.HandleReceived(context.Background(), ReceivedData{EventID: "c2", ProviderMessageID: "pc2", From: "5511", Type: "interactive", ReplyID: "opt-0", ReplyTitle: full[:20]})
	if err != nil {
		t.Fatalf("turn2: %v", err)
	}
	if bot.lastContMsg != full {
		t.Errorf("continue msg = %q, want full label %q", bot.lastContMsg, full)
	}
}
