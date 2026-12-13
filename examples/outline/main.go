// The outline example reads a markdown file, prints its headings with the
// line of each one, and then renders one section of it.
//
//	go run ./examples/outline README.md Install
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: outline FILE [SECTION]")
		os.Exit(2)
	}
	source, err := os.ReadFile(os.Args[1]) //nolint:gosec // the user names the file
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// A document is parsed once. Its outline, sections, links, and code
	// blocks know their lines in the file.
	doc := folio.Parse(source)
	for _, h := range doc.Outline() {
		fmt.Printf("%4d  %s%s\n", h.Line, strings.Repeat("  ", h.Level-1), h.Text)
	}
	if len(os.Args) < 3 {
		return
	}

	// A section is a document too: it can be rendered alone. The query is
	// the text of a heading, its slug, or a path such as "Install > macOS".
	section, err := doc.Section(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r, err := folio.New(folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	page, err := r.RenderDocument(section)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println()
	if _, err := page.WriteTo(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
