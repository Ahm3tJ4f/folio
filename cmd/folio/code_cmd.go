package main

import (
	"fmt"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// codeCmd returns the command that lists the code blocks of a document, or
// prints the code of them.
func codeCmd() *cobra.Command {
	var language string
	var index int
	cmd := inspectCmd("code", "List the code blocks of a document, or print their code",
		`List the code blocks of a document: the number of the block, the lines of
the source that it is on, its language, and its first line.

With --index, print the code of one block, as it is in the source. With
--lang, keep only the blocks of a language.`,
		func(doc *folio.Document) error {
			blocks := doc.CodeBlocks()
			if language != "" {
				kept := blocks[:0:0]
				for _, b := range blocks {
					if strings.EqualFold(b.Language, language) {
						kept = append(kept, b)
					}
				}
				blocks = kept
			}
			if index != 0 {
				if index < 1 || index > len(blocks) {
					return fmt.Errorf("no code block %d: the document has %d", index, len(blocks))
				}
				blocks = blocks[index-1 : index]
			}
			if flags.json {
				if blocks == nil {
					blocks = []folio.CodeBlock{}
				}
				return writeJSON(blocks)
			}
			if index != 0 {
				return writeRaw([]byte(blocks[0].Code))
			}

			p, err := newPrinter()
			if err != nil {
				return err
			}
			for i, b := range blocks {
				first, _, _ := strings.Cut(strings.TrimLeft(b.Code, "\n"), "\n")
				name := b.Language
				if name == "" {
					name = "text"
				}
				fmt.Fprintf(p, "%s  %s  %s  %s\n",
					p.styled(fmt.Sprintf("%2d", i+1), strong),
					p.styled(fmt.Sprintf("%d:%d", b.Line, b.EndLine), quiet),
					p.styled(name, accent),
					printable(strings.TrimSpace(first)))
			}
			return p.done()
		})
	cmd.Example = `  folio code README.md               list the code blocks
  folio code -i 2 README.md | sh     run the second block
  folio code --lang go --json a.md   the Go blocks as JSON`
	cmd.Flags().StringVarP(&language, "lang", "l", "", "only the blocks of this language")
	cmd.Flags().IntVarP(&index, "index", "i", 0, "print the code of the block with this number")
	return cmd
}
