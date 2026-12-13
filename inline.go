package folio

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// The kinds of atoms.
const (
	atomWord  uint8 = iota // text that does not break
	atomSpace              // a space, where a line can break
	atomBreak              // a line break that the document asks for
)

// An atom is the smallest piece of a line of text: a word or a part of a
// word in one style, a space, or a line break.
type atom struct {
	text  string
	width int    // the cells that the text takes
	style cstyle // how the text looks
	link  string // the address that the text links to, if any
	kind  uint8
	glue  bool // true if no line can break before the atom
	fixed bool // true for a space that keeps its width, such as a space in code
}

// A flow is a sequence of atoms: the content of a paragraph, a heading, or
// a table cell, before it is cut into lines.
type flow struct {
	atoms []atom
	upper bool // show all letters as capital letters
}

// add puts the string at the end of the text, in the style. Each run of
// white space becomes one space where a line can break.
func (t *flow) add(s string, style cstyle, link string) {
	if t.upper {
		s = strings.ToUpper(s)
	}
	for len(s) > 0 {
		if n := leadingSpace(s); n > 0 {
			t.space(style, link)
			s = s[n:]
			continue
		}
		n := strings.IndexAny(s, " \t\n\r")
		if n < 0 {
			n = len(s)
		}
		t.word(s[:n], style, link)
		s = s[n:]
	}
}

// leadingSpace returns the number of bytes of white space at the start of
// the string.
func leadingSpace(s string) int {
	n := 0
	for n < len(s) && (s[n] == ' ' || s[n] == '\t' || s[n] == '\n' || s[n] == '\r') {
		n++
	}
	return n
}

// space puts a space at the end of the text, unless the text is empty or
// ends with a space or a line break already.
func (t *flow) space(style cstyle, link string) {
	if len(t.atoms) == 0 || t.atoms[len(t.atoms)-1].kind != atomWord {
		return
	}
	t.atoms = append(t.atoms, atom{text: " ", width: 1, style: style, link: link, kind: atomSpace})
}

// lineBreak ends the line at the end of the text.
func (t *flow) lineBreak() {
	t.trimSpace()
	t.atoms = append(t.atoms, atom{kind: atomBreak})
}

// trimSpace removes a space at the end of the text.
func (t *flow) trimSpace() {
	if n := len(t.atoms); n > 0 && t.atoms[n-1].kind == atomSpace {
		t.atoms = t.atoms[:n-1]
	}
}

// word puts text without white space at the end of the text. It joins the
// word that is there already, if no space is between them: the two can be
// parts of one word in different styles.
func (t *flow) word(s string, style cstyle, link string) {
	glue := len(t.atoms) > 0 && t.atoms[len(t.atoms)-1].kind == atomWord

	if isASCII(s) {
		t.atoms = append(t.atoms, atom{text: s, width: len(s), style: style, link: link, glue: glue})
		return
	}
	if s = clean(s); s == "" {
		return
	}
	width := ansi.StringWidth(s)
	if width <= utf8.RuneCountInString(s) {
		t.atoms = append(t.atoms, atom{text: s, width: width, style: style, link: link, glue: glue})
		return
	}

	// The word has wide characters, as Chinese and Japanese text has. A
	// line can break before and after each of them, but not before a
	// closing punctuation mark.
	start := 0 // the start of the narrow characters that wait
	flush := func(end int) {
		if end > start {
			part := s[start:end]
			t.atoms = append(t.atoms, atom{text: part, width: ansi.StringWidth(part), style: style, link: link, glue: glue})
			glue = false
		}
	}
	for pos := 0; pos < len(s); {
		cluster, w := ansi.FirstGraphemeCluster(s[pos:], ansi.GraphemeWidth)
		if len(cluster) == 0 {
			break
		}
		if w >= 2 {
			flush(pos)
			r, _ := utf8.DecodeRuneInString(cluster)
			t.atoms = append(t.atoms, atom{
				text: cluster, width: w, style: style, link: link,
				glue: glue || strings.ContainsRune(noBreakBefore, r),
			})
			glue = false
			start = pos + len(cluster)
		}
		pos += len(cluster)
	}
	flush(len(s))
}

// noBreakBefore holds the wide punctuation marks that do not start a line.
const noBreakBefore = "、。，．：；！？）］｝」』】〉》〕"

// isASCII reports whether the string has only printable ASCII characters.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7E {
			return false
		}
	}
	return true
}

// literal puts the string at the end of the text as it is: a line can break
// at its spaces, but white space is kept and not joined.
func (t *flow) literal(s string, style cstyle, link string) {
	for len(s) > 0 {
		if s[0] == ' ' {
			t.atoms = append(t.atoms, atom{text: " ", width: 1, style: style, link: link, kind: atomSpace, fixed: true})
			s = s[1:]
			continue
		}
		n := strings.IndexByte(s, ' ')
		if n < 0 {
			n = len(s)
		}
		t.word(s[:n], style, link)
		s = s[n:]
	}
}

// naturalWidth returns the width of the text on one line, and the width of
// its longest part that does not break.
func (t *flow) naturalWidth() (line, chunk int) {
	var current, widest, run int
	for _, a := range t.atoms {
		switch a.kind {
		case atomBreak:
			widest = max(widest, current)
			current, run = 0, 0
		case atomSpace:
			current += a.width
			run = 0
		default:
			if !a.glue {
				run = 0
			}
			current += a.width
			run += a.width
			chunk = max(chunk, run)
		}
	}
	return max(widest, current), chunk
}

// empty reports whether the text shows nothing.
func (t *flow) empty() bool {
	for _, a := range t.atoms {
		if a.kind == atomWord {
			return false
		}
	}
	return true
}

// A textLine is one line of a text that was cut into lines.
type textLine struct {
	atoms []atom
	width int
	end   bool // the text ends after the line, or a line break that the document asks for
}

// wrap cuts the text into lines that are at most width cells wide. A line
// breaks at a space. A word that is wider than a line breaks where the
// line ends.
func (t *flow) wrap(width int) []textLine {
	w := wrapper{width: max(width, 1)}
	atoms := t.atoms
	for i := 0; i < len(atoms); {
		a := &atoms[i]
		switch a.kind {
		case atomBreak:
			w.current.end = true
			w.flush()
			i++
			continue
		case atomSpace:
			if len(w.current.atoms) > 0 {
				w.pending = a
			}
			i++
			continue
		}

		// Collect the atoms that make one word.
		end, wordWidth := i+1, a.width
		for end < len(atoms) && atoms[end].kind == atomWord && atoms[end].glue {
			wordWidth += atoms[end].width
			end++
		}
		w.addWord(atoms[i:end], wordWidth)
		i = end
	}

	if len(w.current.atoms) > 0 || len(w.lines) == 0 {
		w.lines = append(w.lines, w.current)
	}
	w.lines[len(w.lines)-1].end = true
	return w.lines
}

// maxJustifyGap is the widest that justify makes a space, in cells. A line
// that needs wider spaces to fill the column is too short to look good
// stretched, such as a line before a long address.
const maxJustifyGap = 3

// justify stretches the line to the width: it makes the spaces between its
// words wider. The cells that do not share out evenly go to the first
// spaces of an even line, and to the last spaces of an odd line, so that
// no river of space runs down the column. A space in code keeps its
// width. A line that ends a paragraph, or that needs too much space, stays
// as it is.
func justify(tl textLine, width, n int) textLine {
	extra := width - tl.width
	gaps := 0
	for _, a := range tl.atoms {
		if a.kind == atomSpace && !a.fixed {
			gaps++
		}
	}
	if tl.end || extra <= 0 || gaps == 0 || extra > gaps*(maxJustifyGap-1) {
		return tl
	}
	each, rest := extra/gaps, extra%gaps
	k := 0
	for i := range tl.atoms {
		a := &tl.atoms[i]
		if a.kind != atomSpace || a.fixed {
			continue
		}
		wider := a.width + each
		if (n%2 == 0 && k < rest) || (n%2 == 1 && k >= gaps-rest) {
			wider++
		}
		a.text, a.width = strings.Repeat(" ", wider), wider
		k++
	}
	tl.width = width
	return tl
}

// A wrapper cuts a text into lines, one word at a time.
type wrapper struct {
	width   int
	lines   []textLine // the lines that are full
	current textLine   // the line that words are added to
	pending *atom      // a space that waits for the next word
}

// flush starts a new line.
func (w *wrapper) flush() {
	w.lines = append(w.lines, w.current)
	w.current = textLine{}
	w.pending = nil
}

// addWord adds the atoms of a word, which is wordWidth cells wide, after
// the space before it. If the word does not fit on the line, it goes to
// the next line.
func (w *wrapper) addWord(word []atom, wordWidth int) {
	space := 0
	if w.pending != nil {
		space = w.pending.width
	}
	if len(w.current.atoms) > 0 && w.current.width+space+wordWidth > w.width {
		w.flush()
		space = 0
	}
	if w.pending != nil {
		w.current.atoms = append(w.current.atoms, *w.pending)
		w.current.width += space
		w.pending = nil
	}

	if wordWidth <= w.width-w.current.width {
		w.current.atoms = append(w.current.atoms, word...)
		w.current.width += wordWidth
		return
	}
	for _, piece := range word {
		w.fill(piece)
	}
}

// fill adds the atom to the line, and to the lines after it if it does not
// fit: each line is filled to its end. It is for a word that is wider than
// a line.
func (w *wrapper) fill(piece atom) {
	for piece.width > 0 {
		room := w.width - w.current.width
		if room <= 0 {
			w.flush()
			room = w.width
		}
		head, rest := splitAtom(piece, room)
		if head.width == 0 {
			// Not one character fits. On an empty line, nothing ever
			// will: show it past the edge.
			if len(w.current.atoms) == 0 {
				w.current.atoms = append(w.current.atoms, piece)
				w.current.width += piece.width
				return
			}
			w.flush()
			continue
		}
		w.current.atoms = append(w.current.atoms, head)
		w.current.width += head.width
		piece = rest
	}
}

// splitAtom cuts the atom in two. The first part is the characters that fit
// in width cells.
func splitAtom(a atom, width int) (head, rest atom) {
	if a.width <= width {
		return a, atom{}
	}

	head, rest = a, a
	if isASCII(a.text) {
		head.text, head.width = a.text[:width], width
		rest.text, rest.width = a.text[width:], a.width-width
		return head, rest
	}

	pos, taken := 0, 0
	for pos < len(a.text) {
		cluster, w := ansi.FirstGraphemeCluster(a.text[pos:], ansi.GraphemeWidth)
		if len(cluster) == 0 || taken+w > width {
			break
		}
		pos += len(cluster)
		taken += w
	}
	head.text, head.width = a.text[:pos], taken
	rest.text, rest.width = a.text[pos:], a.width-taken
	return head, rest
}

// hardWrap cuts the atoms into lines of exactly width cells, without
// regard for words. Code is wrapped in this way: its spaces count.
func hardWrap(atoms []atom, width int) []textLine {
	width = max(width, 1)

	var lines []textLine
	var current textLine
	for _, piece := range atoms {
		for piece.width > 0 {
			room := width - current.width
			if room <= 0 {
				lines = append(lines, current)
				current = textLine{}
				room = width
			}
			head, rest := splitAtom(piece, room)
			if head.width == 0 {
				if len(current.atoms) == 0 {
					current.atoms = append(current.atoms, piece)
					current.width += piece.width
					break
				}
				lines = append(lines, current)
				current = textLine{}
				continue
			}
			current.atoms = append(current.atoms, head)
			current.width += head.width
			piece = rest
		}
	}
	return append(lines, current)
}

// truncate cuts the atoms at width cells and ends them with the tail, if
// they are wider.
func truncate(atoms []atom, width int, tail atom) textLine {
	var line textLine
	for _, a := range atoms {
		line.width += a.width
	}
	if line.width <= width {
		line.atoms = atoms
		return line
	}

	line = textLine{}
	room := max(0, width-tail.width)
	for _, a := range atoms {
		if line.width+a.width > room {
			head, _ := splitAtom(a, room-line.width)
			if head.width > 0 {
				line.atoms = append(line.atoms, head)
				line.width += head.width
			}
			break
		}
		line.atoms = append(line.atoms, a)
		line.width += a.width
	}
	if tail.width > 0 && line.width+tail.width <= width {
		line.atoms = append(line.atoms, tail)
		line.width += tail.width
	}
	return line
}
