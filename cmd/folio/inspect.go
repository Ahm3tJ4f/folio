package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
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

// inspectCmd returns a command that reads a document and prints a list
// about it, as text or as JSON.
func inspectCmd(use, short, long string, run func(doc *folio.Document) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use + " [FILE|DIR|URL|-]",
		Short: short,
		Long:  long,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, doc, err := load(cmd.Context(), args)
			if err != nil {
				return err
			}
			return run(doc)
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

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
