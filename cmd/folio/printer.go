package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio"
)

// The styles of the lists that the commands print.
var (
	quiet  = folio.Style{Color: "faint"}
	strong = folio.Style{Color: "strong", Bold: true}
	accent = folio.Style{Color: "accent"}
)

// A printer writes lists to stdout, in the colors of the theme when stdout
// is a terminal.
type printer struct {
	*bufio.Writer
	r *folio.Renderer
}

// newPrinter returns a printer for stdout.
func newPrinter() (*printer, error) {
	r, err := newRenderer(cfg.Width, colorProfile())
	if err != nil {
		return nil, err
	}
	return &printer{Writer: bufio.NewWriter(os.Stdout), r: r}, nil
}

// styled returns the text in the style. Control characters are taken out
// of the text: a document must not be able to change the state of the
// terminal.
func (p *printer) styled(text string, style folio.Style) string {
	return p.r.Styled(printable(text), style)
}

// printable returns the text without control characters. A tab becomes a
// space.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r < 0x20, r == 0x7F, r >= 0x80 && r <= 0x9F:
			return -1
		default:
			return r
		}
	}, text)
}

// done writes what the printer holds to stdout.
func (p *printer) done() error {
	if err := p.Flush(); err != nil {
		return fmt.Errorf("unable to write: %w", err)
	}
	return nil
}
