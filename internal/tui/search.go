package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A match is a place on the page where a search matches.
type match struct {
	line       int // the line of the page
	start, end int // the bytes of the match in the content of the viewport
}

// spaces matches a run of spaces in a query.
var spaces = regexp.MustCompile(` +`)

// pattern returns the expression that finds the query. The search ignores
// case, unless the query has an upper-case letter. A space in the query
// matches one space or more, so a search finds text in justified lines,
// where the spaces are wider.
func pattern(query string) *regexp.Regexp {
	expr := spaces.ReplaceAllString(regexp.QuoteMeta(query), " +")
	if strings.ToLower(query) == query {
		expr = "(?i)" + expr
	}
	return regexp.MustCompile(expr)
}

// search returns where the expression matches the text of the lines. The
// matches are bytes in the content that the viewport makes of the lines. The
// search skips the escape sequences that style the lines, so that a search
// for "38" does not match a color.
func search(lines []string, re *regexp.Regexp) []match {
	var matches []match
	offset := 0 // where the line starts in the content
	for i, line := range lines {
		text, index := visibleText(line)
		for _, loc := range re.FindAllStringIndex(text, -1) {
			if loc[0] == loc[1] {
				continue
			}
			matches = append(matches, match{
				line:  i,
				start: offset + index[loc[0]],
				end:   offset + index[loc[1]-1] + 1,
			})
		}
		offset += len(line) + 1 // and the line break
	}
	return matches
}

// visibleText returns the text that the styled line shows, and for each of
// its bytes, where the byte is in the line.
func visibleText(line string) (string, []int) {
	var (
		text  strings.Builder
		index []int
		state byte
	)
	for pos := 0; pos < len(line); {
		seq, width, n, newState := ansi.DecodeSequence(line[pos:], state, nil)
		if width > 0 {
			text.WriteString(seq)
			for i := range n {
				index = append(index, pos+i)
			}
		}
		state = newState
		pos += n
	}
	return text.String(), index
}

// nearestMatch returns the first match on the line or after it, or -1 if
// there is none. The viewport selects the same match when it gets the
// highlights, and again each time it scrolls.
func nearestMatch(matches []match, line int) int {
	for i, m := range matches {
		if m.line >= line {
			return i
		}
	}
	return -1
}

// highlights returns the matches as the byte ranges that the viewport
// highlights.
func highlights(matches []match) [][]int {
	ranges := make([][]int, len(matches))
	for i, m := range matches {
		ranges[i] = []int{m.start, m.end}
	}
	return ranges
}
