package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/editor"
)

// editorFinishedMsg is sent when the editor has closed.
type editorFinishedMsg struct{ err error }

// openEditor opens the file in the editor of the user, at the line, if the
// editor is one that can open a file at a line.
func openEditor(path string, lineno int) tea.Cmd {
	cb := func(err error) tea.Msg {
		return editorFinishedMsg{err}
	}
	cmd, err := editor.Cmd("Folio", path, editor.LineNumber(lineno))
	if err != nil {
		return func() tea.Msg { return cb(err) }
	}
	return tea.ExecProcess(cmd, cb)
}
