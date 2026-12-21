package translate

import (
	"errors"
	"strings"
	"testing"

	"github.com/lidmo/lidmo-typebot/internal/typebot"
)

func textMsg(s string) typebot.Message  { return typebot.Message{Type: "text", Text: s} }
func imageMsg(u string) typebot.Message { return typebot.Message{Type: "image", URL: u} }

func choiceInput(labels ...string) *typebot.Input {
	in := &typebot.Input{Type: "choice input"}
	for i, l := range labels {
		in.Items = append(in.Items, typebot.ChoiceItem{ID: string(rune('a' + i)), Label: l})
	}
	return in
}

func TestTranslate_CoalescesConsecutiveTextBubbles(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{Messages: []typebot.Message{textMsg("a"), textMsg("b")}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 || out[0].Type != "text" || out[0].Text != "a\nb" {
		t.Errorf("out = %+v", out)
	}
}

func TestTranslate_ImageBubble_ProducesMediaLinkSend(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{Messages: []typebot.Message{imageMsg("https://cdn.test/p.png")}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 || out[0].Type != "image" || out[0].Media == nil || out[0].Media.Link != "https://cdn.test/p.png" {
		t.Errorf("out = %+v", out)
	}
}

func TestTranslate_ChoiceLE3_ProducesButtonsWithPrecedingBubbleAsBody_BubbleNotDoubleSent(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{
		Messages: []typebot.Message{textMsg("Prompt?")},
		Input:    choiceInput("Sim", "Não"),
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected only the interactive send, got %+v", out)
	}
	it := out[0].Interactive
	if out[0].Type != "interactive" || it == nil || it.Kind != "button" || it.Body != "Prompt?" {
		t.Fatalf("interactive = %+v (type %q)", it, out[0].Type)
	}
	if len(it.Buttons) != 2 || it.Buttons[0].Title != "Sim" {
		t.Errorf("buttons = %+v", it.Buttons)
	}
}

func TestTranslate_Choice4to10_ProducesListWithButtonText(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{
		Messages: []typebot.Message{textMsg("Menu")},
		Input:    choiceInput("A", "B", "C", "D"),
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("out = %+v", out)
	}
	it := out[0].Interactive
	if it == nil || it.Kind != "list" || it.Body != "Menu" || it.ButtonText == "" {
		t.Fatalf("interactive = %+v", it)
	}
	if len(it.Sections) != 1 || len(it.Sections[0].Rows) != 4 {
		t.Errorf("sections = %+v", it.Sections)
	}
}

func TestTranslate_TruncatesButtonAndRowLabels(t *testing.T) {
	long := strings.Repeat("á", 30) // 30 multibyte runes

	// buttons (<=3): title capped at 20 runes
	btn, err := Translate(typebot.ChatResponse{Input: choiceInput(long, long)})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if n := len([]rune(btn[len(btn)-1].Interactive.Buttons[0].Title)); n != 20 {
		t.Errorf("button title runes = %d, want 20", n)
	}

	// list (4..10): row title capped at 24 runes
	lst, err := Translate(typebot.ChatResponse{Input: choiceInput(long, long, long, long)})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if n := len([]rune(lst[len(lst)-1].Interactive.Sections[0].Rows[0].Title)); n != 24 {
		t.Errorf("row title runes = %d, want 24", n)
	}
}

func TestTranslate_ChoiceWithNoPrecedingText_UsesDefaultBody(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{Input: choiceInput("A", "B")})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 || out[0].Interactive == nil || out[0].Interactive.Body == "" {
		t.Errorf("out = %+v", out)
	}
}

func TestTranslate_ChoiceOver10_ReturnsErrTooManyChoices(t *testing.T) {
	labels := make([]string, 11)
	for i := range labels {
		labels[i] = "x"
	}
	_, err := Translate(typebot.ChatResponse{Input: choiceInput(labels...)})
	if !errors.Is(err, ErrTooManyChoices) {
		t.Fatalf("err = %v, want ErrTooManyChoices", err)
	}
}

func TestTranslate_TextInput_NoInteractive(t *testing.T) {
	out, err := Translate(typebot.ChatResponse{
		Messages: []typebot.Message{textMsg("Digite seu nome")},
		Input:    &typebot.Input{Type: "text input"},
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(out) != 1 || out[0].Type != "text" {
		t.Errorf("out = %+v", out)
	}
}
