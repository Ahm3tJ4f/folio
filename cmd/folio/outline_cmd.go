package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// outlineCmd returns the command that lists the headings of a document.
func outlineCmd() *cobra.Command {
	var depth int
	cmd := inspectCmd("outline", "List the headings of a document",
		`List the headings of a document, each with the line of the source that it
is on. The text of a heading, or its slug, selects its section with the
--section flag.

With --json, each heading has its level, text, slug, first and last line,
and the path of the headings above it.`,
		func(doc *folio.Document) error {
			outline := doc.Outline()
			if depth > 0 {
				kept := outline[:0:0]
				for _, h := range outline {
					if h.Level <= depth {
						kept = append(kept, h)
					}
				}
				outline = kept
			}
			if flags.json {
				if outline == nil {
					outline = []folio.Heading{}
				}
				return writeJSON(outline)
			}

			p, err := newPrinter()
			if err != nil {
				return err
			}
			highest, digits := 6, 1
			for _, h := range outline {
				highest = min(highest, h.Level)
				digits = max(digits, len(strconv.Itoa(h.Line)))
			}
			for _, h := range outline {
				style := folio.Style{Color: "text"}
				if h.Level == highest {
					style = strong
				}
				fmt.Fprintf(p, "%s  %s%s\n",
					p.styled(fmt.Sprintf("%*d", digits, h.Line), quiet),
					strings.Repeat("  ", h.Level-highest),
					p.styled(h.Text, style))
			}
			return p.done()
		})
	cmd.Flags().IntVarP(&depth, "depth", "d", 0, "only the headings down to this level")
	return cmd
}
