// The codeblock example draws the code blocks of one language itself: each
// line of a "steps" block becomes a box, and arrows join the boxes.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/charmbracelet/x/ansi"
)

const in = "## Deploy\n\nEach push to main goes through these steps:\n\n" +
	"```steps\nRun the tests\nBuild the image\nRoll out to 5% of the servers\nRoll out to all of them\n```\n\n" +
	"Other code blocks keep their usual look:\n\n```sh\nmake deploy\n```\n"

// steps draws a "steps" code block as boxes, one under the other.
func steps(ctx *folio.Context, block folio.CodeBlock) ([]string, bool) {
	border := folio.Style{Color: "faint"}
	text := folio.Style{Color: "strong", Bold: true}
	arrow := folio.Style{Color: "accent"}

	// All the boxes are as wide as the widest step, and fit the column.
	names := strings.Split(strings.TrimSpace(block.Code), "\n")
	width := 0
	for i, name := range names {
		names[i] = strings.TrimSpace(name)
		width = max(width, ansi.StringWidth(names[i]))
	}
	width = min(width, ctx.Width()-4)

	var lines []string
	for i, name := range names {
		name = ansi.Truncate(name, width, "…")
		pad := strings.Repeat(" ", width-ansi.StringWidth(name))
		if i > 0 {
			lines = append(lines, strings.Repeat(" ", width/2+1)+ctx.Styled("↓", arrow))
		}
		lines = append(lines,
			ctx.Styled("╭"+strings.Repeat("─", width+2)+"╮", border),
			ctx.Styled("│ ", border)+ctx.Styled(name, text)+pad+ctx.Styled(" │", border),
			ctx.Styled("╰"+strings.Repeat("─", width+2)+"╯", border),
		)
	}
	return lines, true
}

func main() {
	out, err := folio.RenderString(in,
		folio.WithCodeBlock("steps", steps),
		folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
