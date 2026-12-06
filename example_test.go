package folio_test

import (
	"fmt"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio"
)

const readme = `# Folio

Read markdown in the terminal.

## Install

` + "```sh\ngo install github.com/ahm3tj4f/folio/cmd/folio@latest\n```" + `

## Usage

Run ` + "`folio README.md`" + `.
`

// A renderer is made once and used for many documents.
func ExampleNew() {
	r, err := folio.New(
		folio.WithThemeName("gruvbox-light"),
		folio.WithWidth(40),
		folio.WithColorProfile(folio.NoTTY), // plain text, for this example
	)
	if err != nil {
		panic(err)
	}
	page, err := r.Render([]byte("Some *markdown*, set like a **book**."))
	if err != nil {
		panic(err)
	}
	_, _ = page.WriteTo(os.Stdout)
	// Output:
	// Some markdown, set like a book.
}

// The outline of a document gives the line of each heading in the source.
func ExampleDocument_Outline() {
	doc := folio.Parse([]byte(readme))
	for _, h := range doc.Outline() {
		fmt.Printf("%2d %s%s\n", h.Line, strings.Repeat("  ", h.Level-1), h.Text)
	}
	// Output:
	//  1 Folio
	//  5   Install
	// 11   Usage
}

// A section of a document can be read as markdown, or rendered alone.
func ExampleDocument_Section() {
	doc := folio.Parse([]byte(readme))
	install, err := doc.Section("install")
	if err != nil {
		panic(err)
	}
	fmt.Printf("lines %d to %d\n", install.FirstLine(), install.LastLine())
	fmt.Print(string(install.Source()))
	// Output:
	// lines 5 to 10
	// ## Install
	//
	// ```sh
	// go install github.com/ahm3tj4f/folio/cmd/folio@latest
	// ```
}

// A patch changes a part of a theme and keeps the rest.
func ExampleTheme_Patch() {
	theme, err := folio.LookupTheme("tokyo-night")
	if err != nil {
		panic(err)
	}
	theme, err = theme.Patch([]byte(`{
		// Theme files can have comments.
		"palette": {"accent": "#FF9E64"},
		"h2": {"rule": "below"},
	}`))
	if err != nil {
		panic(err)
	}
	fmt.Println(theme.Name, theme.Palette.Accent, theme.H2.Rule)
	// Output:
	// Tokyo Night #FF9E64 below
}

// A program can draw some code blocks itself, such as diagrams.
func ExampleWithCodeBlock() {
	diagram := func(ctx *folio.Context, block folio.CodeBlock) ([]string, bool) {
		lines := strings.Split(strings.TrimSpace(block.Code), "\n")
		return []string{ctx.Styled(fmt.Sprintf("[a diagram of %d lines]", len(lines)), folio.Style{Italic: true})}, true
	}
	out, err := folio.RenderString("```mermaid\ngraph TD\n  A --> B\n```",
		folio.WithCodeBlock("mermaid", diagram),
		folio.WithColorProfile(folio.NoTTY),
	)
	if err != nil {
		panic(err)
	}
	fmt.Print(out)
	// Output:
	// [a diagram of 2 lines]
}
