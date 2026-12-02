package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestSelectedMatch checks that the match that the status bar counts is the
// match that the viewport highlights, also when the page scrolls.
func TestSelectedMatch(t *testing.T) {
	var doc strings.Builder
	for i := range 40 {
		fmt.Fprintf(&doc, "Paragraph %d has a word in it.\n\n", i+1)
	}
	m := newModel(Config{Theme: "dark", MaxWidth: 78}, []byte(doc.String()), nil)
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	m = update(t, m, keys("/", "w", "o", "r", "d", "enter")...)

	// The steps follow on from each other.
	tt := []struct {
		name string
		msgs []tea.Msg
	}{
		{name: "next match", msgs: keys("n", "n")},
		{name: "scroll down", msgs: keys("j", "j", "j", "j", "j")},
		{name: "next match after a scroll", msgs: keys("n")},
		{name: "page down", msgs: keys("space")},
		{name: "mouse wheel", msgs: []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelDown}}},
		{name: "bottom", msgs: keys("G")},
		{name: "bottom again", msgs: keys("N", "G")},
		{name: "top", msgs: keys("g")},
		{name: "previous match", msgs: keys("N")},
		{name: "up at the top", msgs: keys("g", "n", "k")},
	}
	for _, v := range tt {
		m = update(t, m, v.msgs...)
		want := -1
		if m.current >= 0 {
			want = m.matches[m.current].line
		}
		if got := selectedLine(m); got != want {
			t.Errorf("%s: expected the match on line %d to be selected, got line %d", v.name, want, got)
		}
	}
}

// update gives the messages to the model, one after the other, and returns
// the model that they make.
func update(t *testing.T, m model, msgs ...tea.Msg) model {
	t.Helper()
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		var ok bool
		if m, ok = next.(model); !ok {
			t.Fatalf("expected a model, got %T", next)
		}
	}
	return m
}

// keys returns the messages of the keys being pressed.
func keys(names ...string) []tea.Msg {
	msgs := make([]tea.Msg, len(names))
	for i, name := range names {
		switch name {
		case "enter":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "space":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		default:
			msgs[i] = tea.KeyPressMsg{Code: rune(name[0]), Text: name}
		}
	}
	return msgs
}

// selectedLine returns the line of the page that shows the selected match,
// or -1 if no line in view does.
func selectedLine(m model) int {
	style, _, _ := strings.Cut(m.styles.selected.Render("x"), "x")
	for i, line := range strings.Split(m.viewport.View(), "\n") {
		if strings.Contains(line, style) {
			return m.viewport.YOffset() + i
		}
	}
	return -1
}
