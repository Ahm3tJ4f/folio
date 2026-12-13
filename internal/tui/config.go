package tui

import "github.com/ahm3tj4f/folio"

// Config contains the configuration of the pager.
type Config struct {
	// Path is the file that the document comes from. It is empty when the
	// document comes from stdin.
	Path string

	// Title is the title of the document, such as the name of its file.
	Title string

	// Viewer is the name of the viewer. If it is set, programs, such as
	// coding agents, can control the pager through the socket of the
	// viewer: see the package remote.
	Viewer string

	// MustListen makes NewProgram fail if it cannot listen on the socket
	// of the viewer. Without it, the pager works without the socket.
	MustListen bool

	// Theme is the name of the theme that the pager starts with.
	Theme string

	// DarkTheme and LightTheme are the names of the themes that the pager
	// switches between.
	DarkTheme, LightTheme string

	// MaxWidth is the widest that the text column gets, in cells. On a
	// narrower screen, the column is narrower.
	MaxWidth int

	// EnableMouse lets the pager use the mouse: the wheel scrolls the page,
	// and a drag selects text and copies it. Without it, the terminal
	// selects text itself.
	EnableMouse bool

	// WheelLines is the number of lines that each event of the mouse wheel
	// scrolls. With 0, a local terminal on macOS scrolls one line for each
	// event, and other terminals scroll more lines when the wheel turns
	// faster.
	WheelLines int

	// Line is the line of the source that the pager opens the page at.
	Line int

	// Options are the options of the renderer. The pager sets the theme
	// and the width itself.
	Options []folio.Option

	// LoadTheme returns the theme with the name. If it is nil, the pager
	// uses [folio.LoadTheme].
	LoadTheme func(name string) (*folio.Theme, error)

	// Select returns the part of the document that the pager shows. If it
	// is nil, the pager shows the whole document.
	Select func(doc *folio.Document) (*folio.Document, error)
}

// loadTheme returns the theme with the name.
func (c Config) loadTheme(name string) (*folio.Theme, error) {
	if c.LoadTheme != nil {
		return c.LoadTheme(name)
	}
	return folio.LoadTheme(name) //nolint:wrapcheck // the error names the theme
}
