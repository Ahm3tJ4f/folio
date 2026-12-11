package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/charmbracelet/x/ansi"
)

// TestSelectedMatch checks that the match that the status bar counts is the
// match that the viewport highlights, also when the page scrolls.
func TestSelectedMatch(t *testing.T) {
	var doc strings.Builder
	for i := range 40 {
		fmt.Fprintf(&doc, "Paragraph %d has a word in it.\n\n", i+1)
	}
	m := newTestModel(t, doc.String())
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

// TestOutline checks that the list of headings scrolls the page to the
// selected heading, and that esc brings the page back.
func TestOutline(t *testing.T) {
	var doc strings.Builder
	for i := range 6 {
		fmt.Fprintf(&doc, "## Section %d\n\n", i+1)
		for range 10 {
			doc.WriteString("A paragraph of the section.\n\n")
		}
	}
	m := newTestModel(t, doc.String())
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})

	m = update(t, m, keys("o", "down", "down")...)
	if m.state != stateOutline {
		t.Fatalf("expected the outline to be open, got %s", m.state)
	}
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[2].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[2].Line, got)
	}

	m = update(t, m, keys("esc")...)
	if m.state != stateBrowse || m.viewport.YOffset() != 0 {
		t.Errorf("expected the page to be back at the top, got %s at line %d", m.state, m.viewport.YOffset())
	}

	// The text that is typed filters the list.
	m = update(t, m, keys("o", "5", "enter")...)
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[4].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[4].Line, got)
	}

	// The next heading and the previous heading.
	m = update(t, m, keys("]", "[", "[")...)
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[3].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[3].Line, got)
	}
}

// TestThemes checks that the list of themes shows the page in the selected
// theme, and that esc brings the theme back.
func TestThemes(t *testing.T) {
	m := newTestModel(t, "# Title\n\nSome text.\n")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	before := strings.Join(m.page.Lines, "\n")

	m = update(t, m, keys("T", "t", "o", "k", "y", "o")...)
	if !strings.HasPrefix(m.theme, "tokyo-night") {
		t.Fatalf("expected a Tokyo Night theme, got %q", m.theme)
	}
	if strings.Join(m.page.Lines, "\n") == before {
		t.Error("expected the page to change with the theme")
	}

	m = update(t, m, keys("esc")...)
	if m.theme != folio.DefaultDarkTheme || strings.Join(m.page.Lines, "\n") != before {
		t.Errorf("expected the first theme and page to be back, got theme %q", m.theme)
	}

	m = update(t, m, keys("t")...)
	if m.theme != folio.DefaultLightTheme {
		t.Errorf("expected the light theme, got %q", m.theme)
	}
}

// newTestModel returns a pager for the markdown.
func newTestModel(t *testing.T, markdown string) model {
	t.Helper()
	m, err := newModel(Config{
		Theme:      folio.DefaultDarkTheme,
		DarkTheme:  folio.DefaultDarkTheme,
		LightTheme: folio.DefaultLightTheme,
		MaxWidth:   78,
		Options:    []folio.Option{folio.WithColorProfile(folio.TrueColor)},
	}, []byte(markdown), nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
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
		case "esc":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyDown}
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

// TestSelection checks that a drag over the page selects the text under
// it, that the selection shows, and that a click clears it.
func TestSelection(t *testing.T) {
	m := newTestModel(t, "First paragraph of text.\n\nSecond paragraph, longer.\n\nThird.\n")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})

	// Find the row and the column of the first paragraph on the screen.
	row, col := -1, -1
	for i, line := range strings.Split(m.viewport.View(), "\n") {
		if c := strings.Index(ansi.Strip(line), "First"); c >= 0 {
			row, col = i, c
			break
		}
	}
	if row < 0 {
		t.Fatal("expected the first paragraph on the screen")
	}

	// Drag from "paragraph" on the first line to the "o" of "Second", two
	// lines down. The cells at both ends are selected.
	m = update(t, m,
		tea.MouseClickMsg{X: col + 6, Y: row, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: col + 3, Y: row + 2, Button: tea.MouseLeft},
	)
	if got, want := m.selectedText(), "paragraph of text.\n\nSeco"; got != want {
		t.Errorf("expected the selection %q, got %q", want, got)
	}
	sgr, _, _ := strings.Cut(m.renderer.Styled("x", m.styles.pager.Selection), "x")
	if !strings.Contains(m.View().Content, sgr+"paragraph of text.") {
		t.Error("expected the view to show the selection")
	}

	// Letting go keeps the selection, so that c can copy it again.
	m = update(t, m, tea.MouseReleaseMsg{X: col + 3, Y: row + 2, Button: tea.MouseLeft})
	if m.sel == nil || m.sel.active || m.statusMessage.message != "copied 3 lines" {
		t.Errorf("expected a selection that is copied, got %+v and %q", m.sel, m.statusMessage.message)
	}

	// A click without a drag clears the selection.
	m = update(t, m,
		tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft},
	)
	if m.sel != nil {
		t.Errorf("expected a click to clear the selection, got %+v", m.sel)
	}
}
