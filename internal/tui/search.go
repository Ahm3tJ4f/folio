package tui

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ahm3tj4f/folio"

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

// search returns where the expression matches the text of the lines of the
// page. The matches are bytes in the content that the viewport makes of the
// lines. The search skips the escape sequences that style the lines, so
// that a search for "38" does not match a color. A heading in big letters
// matches by its words, once: the match is the middle line of its letters.
func search(page *folio.Page, re *regexp.Regexp) []match {
	var matches []match
	offset := 0 // where the line starts in the content
	for i, line := range page.Lines {
		text, index := visibleText(line)
		if big, ok := page.BigHeadingAt(i); ok {
			start := strings.IndexAny(text, blockGlyphs)
			if i == (big.First+big.Last)/2 && start >= 0 && re.MatchString(big.Text) {
				end := strings.LastIndexAny(text, blockGlyphs)
				_, size := utf8.DecodeRuneInString(text[end:])
				matches = append(matches, match{line: i, start: offset + index[start], end: offset + index[end+size-1] + 1})
			}
			offset += len(line) + 1
			continue
		}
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

// blockGlyphs are the cells that big letters are made of.
const blockGlyphs = "▀▄█"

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

// paintBigMatches shows the matches of headings in big letters: the style
// of a match goes over all the lines of the letters, as one box. On one
// line alone, it would cut the letters in two.
func (m model) paintBigMatches(rows []string) {
	top := m.viewport.YOffset()
	margin := strings.Repeat(" ", m.margin())
	for i, mt := range m.matches {
		big, ok := m.page.BigHeadingAt(mt.line)
		if !ok || big.Last < top || big.First >= top+len(rows) {
			continue
		}
		style := m.styles.pager.Match
		if i == m.current {
			style = m.styles.pager.SelectedMatch
		}
		from, to := letterColumns(m.page.Lines[big.First : big.Last+1])
		for line := max(big.First, top); line <= big.Last && line-top < len(rows); line++ {
			text := m.page.Lines[line]
			letters := ansi.Cut(text, from, to)
			if style.Color != "" {
				letters = m.renderer.Styled(ansi.Strip(letters), style)
			} else {
				letters = m.renderer.Band(letters, to-from, style.Background)
			}
			rows[line-top] = margin + ansi.Cut(text, 0, from) + letters + ansi.Cut(text, to, ansi.StringWidth(text))
		}
	}
}

// letterColumns returns the cells that the big letters take in the lines:
// from the first block to the end of the last one, on any of the lines.
func letterColumns(lines []string) (from, to int) {
	from = -1
	for _, line := range lines {
		cells := []rune(ansi.Strip(line))
		for x, c := range cells {
			if strings.ContainsRune(blockGlyphs, c) {
				if from < 0 || x < from {
					from = x
				}
				to = max(to, x+1)
			}
		}
	}
	return max(from, 0), to
}
