package main

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// A grepMatch is a line of a document that matches a pattern, with the
// section that the line is in.
type grepMatch struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	// Section is the path of headings of the section that holds the line.
	// It is empty for a line before the first heading.
	Section []string `json:"section"`
	// Slug is the slug of the heading of the section, for --section.
	Slug string `json:"slug,omitempty"`
}

// grepCmd returns the command that finds the lines of a document that
// match a pattern, with the sections that they are in.
func grepCmd() *cobra.Command {
	var ignoreCase, fixed bool
	cmd := &cobra.Command{
		Use:   "grep PATTERN [FILE|DIR|URL|-]",
		Short: "Find the lines that match a pattern, with their sections",
		Long: `Find the lines of a document that match a pattern. Each match shows its
line number and the path of headings of the section that it is in. Use the
path or the slug with --section to read the whole section.

The pattern is a regular expression of Go. The search ignores case, unless
the pattern has a capital letter. The search reads the markdown, not the
page.`,
		Example: `  folio grep timeout README.md           find "timeout", with its sections
  folio grep -F 'a.b()' README.md         find the text as it is
  folio grep --json 'TODO|FIXME' notes.md  the matches as JSON`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			expr := args[0]
			if fixed {
				expr = regexp.QuoteMeta(expr)
			}
			if ignoreCase || strings.ToLower(args[0]) == args[0] {
				expr = "(?i)" + expr
			}
			re, err := regexp.Compile(expr)
			if err != nil {
				return fmt.Errorf("unable to read the pattern: %w", err)
			}

			_, doc, err := load(cmd.Context(), args[1:])
			if err != nil {
				return err
			}
			matches := grep(doc, re)
			if flags.json {
				return writeJSON(matches)
			}
			if len(matches) == 0 {
				return errNoMatches
			}
			return printMatches(matches, re)
		},
	}
	cmd.Flags().BoolVarP(&ignoreCase, "ignore-case", "i", false, "ignore case, also when the pattern has a capital letter")
	cmd.Flags().BoolVarP(&fixed, "fixed-strings", "F", false, "find the pattern as text, not as a regular expression")
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

// errNoMatches is the error when no line matches. As with grep, the exit
// status is 1, and nothing is written to stderr.
var errNoMatches = errSilent{code: 1}

// An errSilent ends folio with a status, and writes nothing.
type errSilent struct{ code int }

// Error returns the exit status as text.
func (e errSilent) Error() string { return "exit status " + strconv.Itoa(e.code) }

// grep returns the lines of the document that match the expression.
func grep(doc *folio.Document, re *regexp.Regexp) []grepMatch {
	matches := []grepMatch{}
	scanner := bufio.NewScanner(bytes.NewReader(doc.Source()))
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	for n := doc.FirstLine(); scanner.Scan(); n++ {
		text := scanner.Text()
		if !re.MatchString(text) {
			continue
		}
		m := grepMatch{Line: n, Text: text, Section: []string{}}
		if h, ok := doc.HeadingAt(n); ok {
			m.Section, m.Slug = h.Path, h.Slug
		}
		matches = append(matches, m)
	}
	return matches
}

// printMatches prints the matches, below the path of their section. The
// part of a line that matches is in the accent color.
func printMatches(matches []grepMatch, re *regexp.Regexp) error {
	p, err := newPrinter()
	if err != nil {
		return err
	}
	digits := len(strconv.Itoa(matches[len(matches)-1].Line))
	section := "\x00" // no section is printed yet
	for _, m := range matches {
		if path := strings.Join(m.Section, " > "); path != section {
			if section != "\x00" {
				fmt.Fprintln(p)
			}
			section = path
			if path == "" {
				path = "(before the first heading)"
			}
			fmt.Fprintln(p, p.styled(path, strong))
		}
		text := printable(m.Text)
		var line strings.Builder
		last := 0
		for _, loc := range re.FindAllStringIndex(text, -1) {
			line.WriteString(text[last:loc[0]])
			line.WriteString(p.r.Styled(text[loc[0]:loc[1]], folio.Style{Color: "accent", Bold: true}))
			last = loc[1]
		}
		line.WriteString(text[last:])
		fmt.Fprintf(p, "%s  %s\n", p.styled(fmt.Sprintf("%*d", digits, m.Line), quiet), line.String())
	}
	return p.done()
}
