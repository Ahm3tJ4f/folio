package ui

import "path/filepath"

// Config contains the configuration of the pager.
type Config struct {
	// Theme is the color theme: "dark", "light", or "auto" for the theme
	// that suits the system.
	Theme string `env:"FOLIO_THEME" envDefault:"auto"`

	// MaxWidth is the widest that the text column gets, in cells. On a
	// narrower screen, the column is narrower.
	MaxWidth int `env:"FOLIO_WIDTH" envDefault:"78"`

	// EnableMouse lets the mouse wheel scroll the page.
	EnableMouse bool `env:"FOLIO_ENABLE_MOUSE" envDefault:"true"`

	// Path is the file that the document comes from. It is empty when the
	// document comes from stdin.
	Path string
}

// Title returns the title of the document: the name of its file, if any.
func (c Config) Title() string {
	if c.Path == "" {
		return ""
	}
	return filepath.Base(c.Path)
}
