package main

import (
	"fmt"
	"strconv"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// linksCmd returns the command that lists the links of a document.
func linksCmd() *cobra.Command {
	return inspectCmd("links", "List the links and images of a document",
		`List the links and the images of a document: the line of the source, the
address, and the text.`,
		func(doc *folio.Document) error {
			links := doc.Links()
			if flags.json {
				if links == nil {
					links = []folio.Link{}
				}
				return writeJSON(links)
			}

			p, err := newPrinter()
			if err != nil {
				return err
			}
			digits := 1
			for _, link := range links {
				digits = max(digits, len(strconv.Itoa(link.Line)))
			}
			for _, link := range links {
				text := link.Text
				if link.Kind == "image" {
					text = "image: " + text
				}
				fmt.Fprintf(p, "%s  %s", p.styled(fmt.Sprintf("%*d", digits, link.Line), quiet), p.styled(link.URL, accent))
				if text != "" && text != link.URL {
					fmt.Fprintf(p, "  %s", printable(text))
				}
				fmt.Fprintln(p)
			}
			return p.done()
		})
}
