package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// infoCmd returns the command that describes a document.
func infoCmd() *cobra.Command {
	return inspectCmd("info", "Describe a document: its size, headings, links, and code",
		`Describe a document: its title, its size, and how many headings, links,
and code blocks it has.

With --json, the output holds the whole structure of the document: the
front matter, the outline, the links, and the code blocks, each with the
lines of the source that it is on.`,
		func(doc *folio.Document) error {
			info := doc.Info()
			if flags.json {
				return writeJSON(info)
			}

			p, err := newPrinter()
			if err != nil {
				return err
			}
			row := func(name, value string) {
				fmt.Fprintf(p, "%s  %s\n", p.styled(fmt.Sprintf("%-8s", name), quiet), value)
			}
			if info.Title != "" {
				row("Title", p.styled(info.Title, strong))
			}
			row("Lines", fmt.Sprintf("%d to %d", doc.FirstLine(), doc.LastLine()))
			row("Words", fmt.Sprintf("%d, about %d min to read", info.Stats.Words, info.Stats.ReadingMinutes))
			row("Headings", strconv.Itoa(len(info.Outline)))
			row("Links", strconv.Itoa(len(info.Links)))
			row("Code", codeSummary(info.CodeBlocks))
			return p.done()
		})
}

// codeSummary returns how many code blocks there are, and of which
// languages, such as "5 blocks: go 3, sh 2".
func codeSummary(blocks []folio.CodeBlock) string {
	if len(blocks) == 0 {
		return "0 blocks"
	}
	counts := make(map[string]int)
	for _, b := range blocks {
		language := b.Language
		if language == "" {
			language = "text"
		}
		counts[language]++
	}
	languages := make([]string, 0, len(counts))
	for language := range counts {
		languages = append(languages, language)
	}
	sort.Slice(languages, func(i, j int) bool {
		if counts[languages[i]] != counts[languages[j]] {
			return counts[languages[i]] > counts[languages[j]]
		}
		return languages[i] < languages[j]
	})
	for i, language := range languages {
		languages[i] = fmt.Sprintf("%s %d", language, counts[language])
	}
	noun := "blocks"
	if len(blocks) == 1 {
		noun = "block"
	}
	return fmt.Sprintf("%d %s: %s", len(blocks), noun, strings.Join(languages, ", "))
}
