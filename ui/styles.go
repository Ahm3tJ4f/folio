package ui

import (
	"image/color"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/ahm3tj4f/folio/render"
)

// styles contains all styles used in the UI. They are made from the palette
// of the page, so the pager looks like a part of it.
type styles struct {
	paper color.Color // the background of the screen
	text  color.Color // the default color of text

	status   lipgloss.Style // messages in the status line
	error    lipgloss.Style // error messages in the status line
	position lipgloss.Style // how far down the page the view is
	helpKey  lipgloss.Style // keys in the help
	helpText lipgloss.Style // what the keys do
	match    lipgloss.Style // search matches
	selected lipgloss.Style // the selected search match
	search   textinput.Styles
}

// newStyles returns the styles of the pager in the colors of the palette.
func newStyles(p render.Palette) styles {
	fg := func(c string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(c))
	}

	s := styles{
		paper:    lipgloss.Color(p.Paper),
		text:     lipgloss.Color(p.Text),
		status:   fg(p.Muted),
		error:    fg(p.Red),
		position: fg(p.Faint),
		helpKey:  fg(p.Text),
		helpText: fg(p.Muted),
		match:    lipgloss.NewStyle().Background(lipgloss.Color(p.Highlight)),
		selected: fg(p.Paper).Background(lipgloss.Color(p.Yellow)),
	}

	s.search.Focused = textinput.StyleState{
		Prompt:      fg(p.Orange),
		Text:        fg(p.Text),
		Placeholder: fg(p.Faint),
	}
	s.search.Blurred = s.search.Focused
	s.search.Cursor = textinput.CursorStyle{Color: lipgloss.Color(p.Orange)}
	return s
}
