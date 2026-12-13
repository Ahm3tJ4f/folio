// The theme example makes a theme from a palette of colors, changes a part
// of it with a patch, and renders a document in it.
package main

import (
	"fmt"
	"os"

	"github.com/ahm3tj4f/folio"
)

const in = "## Harbor\n\nA theme made from a **palette** of colors, with `code` and a\n[link](https://example.com).\n\n" +
	"> The other styles follow the palette.\n\n```go\nfmt.Println(\"ahoy\")\n```\n"

func main() {
	// A palette names the colors. The styles of the page refer to these
	// names, so the palette is often all that a theme needs.
	theme := folio.NewTheme("Harbor", folio.Dark, folio.Palette{
		Paper:  "#0F1A24",
		Panel:  "#172633",
		Text:   "#C9D6DF",
		Strong: "#F0F5F8",
		Muted:  "#8EA3B0",
		Faint:  "#56697A",
		Accent: "#F2A65A",
		Link:   "#6CC4E8",
		Green:  "#8CC79E",
		Blue:   "#6CC4E8",
	})

	// A patch changes only what it names, as a theme file does.
	theme, err := theme.Patch([]byte(`{
		// Comments are fine.
		"h2": {"rule": "below"},
		"code_block": {"line_numbers": true},
	}`))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	out, err := folio.RenderString(in,
		folio.WithTheme(theme),
		folio.WithWidth(60),
		folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
