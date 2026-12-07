package tui

import (
	"image/color"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/ahm3tj4f/folio"
)

// styles contains the styles that the parts of Bubble Tea need. They are
// made from the theme of the page, so the pager looks like a part of it.
// The pager draws its other parts with the renderer.
type styles struct {
	paper color.Color // the background of the screen, or nil
	text  color.Color // the default color of text, or nil

	pager    folio.PagerStyle
	match    lipgloss.Style // search matches
	selected lipgloss.Style // the selected search match
	input    textinput.Styles
}

// newStyles returns the styles of the pager in the colors of the theme of
// the renderer.
func newStyles(r *folio.Renderer) styles {
	theme := r.Theme()
	lip := func(s folio.Style) lipgloss.Style {
		style := lipgloss.NewStyle().
			Bold(s.Bold).Italic(s.Italic).Underline(s.Underline).
			Strikethrough(s.Strikethrough).Faint(s.Faint)
		if c := r.Color(s.Color); c != "" {
			style = style.Foreground(lipgloss.Color(c))
		}
		if c := r.Color(s.Background); c != "" {
			style = style.Background(lipgloss.Color(c))
		}
		return style
	}

	s := styles{
		pager:    theme.Pager,
		match:    lip(theme.Pager.Match),
		selected: lip(theme.Pager.SelectedMatch),
	}
	if c := r.Color("paper"); c != "" {
		s.paper = lipgloss.Color(c)
	}
	if c := r.Color("text"); c != "" {
		s.text = lipgloss.Color(c)
	}

	s.input.Focused = textinput.StyleState{
		Prompt:      lip(theme.Pager.Prompt),
		Text:        lip(theme.Pager.Item),
		Placeholder: lip(theme.Pager.ItemDetail),
	}
	s.input.Blurred = s.input.Focused
	if c := r.Color(theme.Pager.Prompt.Color); c != "" {
		s.input.Cursor = textinput.CursorStyle{Color: lipgloss.Color(c)}
	}
	return s
}
