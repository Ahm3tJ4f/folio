package folio

import (
	"strings"
	"unicode"
)

// Sizes of headings. A large or a huge heading is drawn in big letters,
// made of blocks, because a terminal shows all its text in one size.
const (
	SizeNormal = "normal" // the size of the text
	SizeLarge  = "large"  // capital letters three lines high
	SizeHuge   = "huge"   // letters four lines high
)

// A font draws text in big letters. Each glyph is a picture of pixels, one
// row of the picture to a string, with # for a pixel that is on. Two rows
// of pixels make one line of text: a cell shows the upper pixel, the lower
// pixel, both, or none. A cell is about twice as high as it is wide, so the
// pixels are square.
type font struct {
	height int             // the rows of pixels of each glyph
	caps   bool            // the font has capital letters only
	space  int             // the width of a space, in pixels
	glyphs map[rune]string // the rows of each glyph, split by /
}

// fontGap is the space between two glyphs, in pixels.
const fontGap = 1

// fontOf returns the font of the size of a heading, or nil for text of
// the normal size.
func fontOf(size string) *font {
	switch size {
	case SizeLarge:
		return &smallCaps
	case SizeHuge:
		return &lcd
	}
	return nil
}

// draw returns the text in big letters, as lines of cells of the same
// width. It reports false if the font has no glyph for a letter of the
// text.
func (ft *font) draw(text string) ([]string, bool) {
	if ft.caps {
		text = strings.ToUpper(text)
	}
	rows := make([]strings.Builder, ft.height)
	for i, r := range []rune(text) {
		var glyph []string
		if unicode.IsSpace(r) {
			glyph = []string{strings.Repeat(".", ft.space)}
		} else {
			g, ok := ft.glyphs[r]
			if !ok {
				return nil, false
			}
			glyph = strings.Split(g, "/")
		}
		for y := range rows {
			b := &rows[y]
			if i > 0 {
				b.WriteString(strings.Repeat(".", fontGap))
			}
			// A glyph can leave out its empty rows at the bottom.
			row := strings.Repeat(".", len(glyph[0]))
			if y < len(glyph) {
				row = glyph[y]
			}
			b.WriteString(row)
		}
	}

	lines := make([]string, (ft.height+1)/2)
	for i := range lines {
		top := rows[2*i].String()
		bottom := strings.Repeat(".", len(top))
		if 2*i+1 < ft.height {
			bottom = rows[2*i+1].String()
		}
		var b strings.Builder
		for x := range len(top) {
			b.WriteString(halfBlocks[[2]bool{top[x] == '#', bottom[x] == '#'}])
		}
		lines[i] = b.String()
	}
	return lines, true
}

// wrap breaks the text into parts that fit in width cells in big letters,
// at its spaces. It reports false if a word does not fit, or if the font
// has no glyph for a letter of the text.
func (ft *font) wrap(text string, width int) ([]string, bool) {
	var parts []string
	current := ""
	for word := range strings.FieldsSeq(text) {
		w, ok := ft.width(word)
		if !ok || w > width {
			return nil, false
		}
		if current == "" {
			current = word
			continue
		}
		if joined, _ := ft.width(current + " " + word); joined <= width {
			current += " " + word
			continue
		}
		parts = append(parts, current)
		current = word
	}
	if current == "" {
		return nil, false
	}
	return append(parts, current), true
}

// width returns the cells that the text takes in big letters. It reports
// false if the font has no glyph for a letter of the text.
func (ft *font) width(text string) (int, bool) {
	if ft.caps {
		text = strings.ToUpper(text)
	}
	w := 0
	for i, r := range []rune(text) {
		if i > 0 {
			w += fontGap
		}
		if unicode.IsSpace(r) {
			w += ft.space
			continue
		}
		g, ok := ft.glyphs[r]
		if !ok {
			return 0, false
		}
		w += strings.IndexByte(g+"/", '/')
	}
	return w, true
}

// withoutSymbols returns the text without its emoji and other symbols,
// which big letters cannot draw. They are pictures, not words, so the
// heading says the same without them.
func withoutSymbols(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.So, unicode.Sk), r == zeroWidthJoiner, r == emojiStyle, r == keycap:
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

// The marks that join emoji, or change how they look.
const (
	zeroWidthJoiner = '\u200d'
	emojiStyle      = '\ufe0f'
	keycap          = '\u20e3'
)

// halfBlocks gives the cell that shows an upper and a lower pixel.
var halfBlocks = map[[2]bool]string{
	{false, false}: " ",
	{true, false}:  "▀",
	{false, true}:  "▄",
	{true, true}:   "█",
}

// lcd is a font of letters seven pixels high, like the letters of a
// display of dots. It has small letters too.
var lcd = font{height: 7, space: 2, glyphs: map[rune]string{
	'A': ".###./#...#/#...#/#####/#...#/#...#/#...#",
	'B': "####./#...#/#...#/####./#...#/#...#/####.",
	'C': ".###./#...#/#..../#..../#..../#...#/.###.",
	'D': "####./#...#/#...#/#...#/#...#/#...#/####.",
	'E': "#####/#..../#..../####./#..../#..../#####",
	'F': "#####/#..../#..../####./#..../#..../#....",
	'G': ".###./#...#/#..../#.###/#...#/#...#/.####",
	'H': "#...#/#...#/#...#/#####/#...#/#...#/#...#",
	'I': "###/.#./.#./.#./.#./.#./###",
	'J': "..###/...#./...#./...#./#..#./#..#./.##..",
	'K': "#...#/#..#./#.#../##.../#.#../#..#./#...#",
	'L': "#..../#..../#..../#..../#..../#..../#####",
	'M': "#...#/##.##/#.#.#/#.#.#/#...#/#...#/#...#",
	'N': "#...#/#...#/##..#/#.#.#/#..##/#...#/#...#",
	'O': ".###./#...#/#...#/#...#/#...#/#...#/.###.",
	'P': "####./#...#/#...#/####./#..../#..../#....",
	'Q': ".###./#...#/#...#/#...#/#.#.#/#..#./.##.#",
	'R': "####./#...#/#...#/####./#.#../#..#./#...#",
	'S': ".####/#..../#..../.###./....#/....#/####.",
	'T': "#####/..#../..#../..#../..#../..#../..#..",
	'U': "#...#/#...#/#...#/#...#/#...#/#...#/.###.",
	'V': "#...#/#...#/#...#/#...#/#...#/.#.#./..#..",
	'W': "#...#/#...#/#...#/#.#.#/#.#.#/#.#.#/.#.#.",
	'X': "#...#/#...#/.#.#./..#../.#.#./#...#/#...#",
	'Y': "#...#/#...#/.#.#./..#../..#../..#../..#..",
	'Z': "#####/....#/...#./..#../.#.../#..../#####",

	'a': "...../...../.###./....#/.####/#...#/.####",
	'b': "#..../#..../#.##./##..#/#...#/#...#/####.",
	'c': "...../...../.###./#..../#..../#...#/.###.",
	'd': "....#/....#/.##.#/#..##/#...#/#...#/.####",
	'e': "...../...../.###./#...#/#####/#..../.###.",
	'f': "..##/.#../###./.#../.#../.#../.#..",
	'g': "...../...../.####/#...#/.####/....#/.###.",
	'h': "#..../#..../#.##./##..#/#...#/#...#/#...#",
	'i': ".#./.../##./.#./.#./.#./###",
	'j': "...#/..../..##/...#/...#/#..#/.##.",
	'k': "#.../#.../#..#/#.#./##../#.#./#..#",
	'l': "##./.#./.#./.#./.#./.#./###",
	'm': "...../...../##.#./#.#.#/#.#.#/#...#/#...#",
	'n': "...../...../#.##./##..#/#...#/#...#/#...#",
	'o': "...../...../.###./#...#/#...#/#...#/.###.",
	'p': "...../...../####./#...#/####./#..../#....",
	'q': "...../...../.##.#/#..##/.####/....#/....#",
	'r': "...../...../#.##./##..#/#..../#..../#....",
	's': "...../...../.###./#..../.###./....#/####.",
	't': ".#../.#../####/.#../.#../.#../..##",
	'u': "...../...../#...#/#...#/#...#/#..##/.##.#",
	'v': "...../...../#...#/#...#/#...#/.#.#./..#..",
	'w': "...../...../#...#/#...#/#.#.#/#.#.#/.#.#.",
	'x': "...../...../#...#/.#.#./..#../.#.#./#...#",
	'y': "...../...../#...#/#...#/.####/....#/.###.",
	'z': "...../...../#####/...#./..#../.#.../#####",

	'0': ".###./#...#/#..##/#.#.#/##..#/#...#/.###.",
	'1': ".#./##./.#./.#./.#./.#./###",
	'2': ".###./#...#/....#/...#./..#../.#.../#####",
	'3': "#####/...#./..#../...#./....#/#...#/.###.",
	'4': "...#./..##./.#.#./#..#./#####/...#./...#.",
	'5': "#####/#..../####./....#/....#/#...#/.###.",
	'6': "..##./.#.../#..../####./#...#/#...#/.###.",
	'7': "#####/....#/...#./..#../.#.../.#.../.#...",
	'8': ".###./#...#/#...#/.###./#...#/#...#/.###.",
	'9': ".###./#...#/#...#/.####/....#/...#./.##..",

	'.':  "././././././#",
	',':  "../../../../.#/.#/#.",
	':':  "././#/././#/.",
	';':  "../../.#/../.#/.#/#.",
	'!':  "#/#/#/#/#/./#",
	'?':  ".###./#...#/....#/...#./..#../...../..#..",
	'\'': "#/#",
	'"':  "#.#/#.#",
	'`':  "#./.#",
	'-':  "..../..../..../####",
	'_':  "...../...../...../...../...../...../#####",
	'(':  "..#/.#./#../#../#../.#./..#",
	')':  "#../.#./..#/..#/..#/.#./#..",
	'[':  "###/#../#../#../#../#../###",
	']':  "###/..#/..#/..#/..#/..#/###",
	'{':  "..#/.#./.#./#../.#./.#./..#",
	'}':  "#../.#./.#./..#/.#./.#./#..",
	'<':  "...#/..#./.#../#.../.#../..#./...#",
	'>':  "#.../.#../..#./...#/..#./.#../#...",
	'/':  "....#/...#./...#./..#../.#.../.#.../#....",
	'\\': "#..../.#.../.#.../..#../...#./...#./....#",
	'|':  "#/#/#/#/#/#/#",
	'&':  ".##../#..#./#.#../.#.../#.#.#/#..#./.##.#",
	'+':  "...../..#../..#../#####/..#../..#..",
	'=':  "...../...../#####/...../#####",
	'#':  ".#.#./.#.#./#####/.#.#./#####/.#.#./.#.#.",
	'@':  ".###./#...#/#.###/#.#.#/#.###/#..../.###.",
	'%':  "##.../##..#/...#./..#../.#.../#..##/...##",
	'*':  "...../..#../#.#.#/.###./#.#.#/..#..",
	'$':  "..#../.####/#.#../.###./..#.#/####./..#..",
	'^':  "..#../.#.#./#...#",
	'~':  "...../...../...../.##.#/#..#.",
}}

// smallCaps is a font of capital letters five pixels high.
var smallCaps = font{height: 5, caps: true, space: 2, glyphs: map[rune]string{
	'A': ".#./#.#/###/#.#/#.#",
	'B': "##./#.#/##./#.#/##.",
	'C': ".##/#../#../#../.##",
	'D': "##./#.#/#.#/#.#/##.",
	'E': "###/#../##./#../###",
	'F': "###/#../##./#../#..",
	'G': ".###/#.../#.##/#..#/.###",
	'H': "#.#/#.#/###/#.#/#.#",
	'I': "###/.#./.#./.#./###",
	'J': "..#/..#/..#/#.#/.#.",
	'K': "#.#/#.#/##./#.#/#.#",
	'L': "#../#../#../#../###",
	'M': "#...#/##.##/#.#.#/#...#/#...#",
	'N': "#..#/##.#/#.##/#..#/#..#",
	'O': ".##./#..#/#..#/#..#/.##.",
	'P': "##./#.#/##./#../#..",
	'Q': ".##./#..#/#..#/#.#./.#.#",
	'R': "##./#.#/##./#.#/#.#",
	'S': ".##/#../.#./..#/##.",
	'T': "###/.#./.#./.#./.#.",
	'U': "#.#/#.#/#.#/#.#/###",
	'V': "#.#/#.#/#.#/#.#/.#.",
	'W': "#...#/#...#/#.#.#/##.##/#...#",
	'X': "#.#/#.#/.#./#.#/#.#",
	'Y': "#.#/#.#/.#./.#./.#.",
	'Z': "###/..#/.#./#../###",

	'0': "###/#.#/#.#/#.#/###",
	'1': ".#./##./.#./.#./###",
	'2': "##./..#/.#./#../###",
	'3': "##./..#/.#./..#/##.",
	'4': "#.#/#.#/###/..#/..#",
	'5': "###/#../##./..#/##.",
	'6': ".##/#../###/#.#/###",
	'7': "###/..#/.#./.#./.#.",
	'8': "###/#.#/###/#.#/###",
	'9': "###/#.#/###/..#/##.",

	'.':  "././././#",
	',':  "../../../.#/#.",
	':':  "./#/./#/.",
	';':  "../.#/../.#/#.",
	'!':  "#/#/#/./#",
	'?':  "##./..#/.#./.../.#.",
	'\'': "#",
	'"':  "#.#",
	'`':  "#./.#",
	'-':  ".../.../###",
	'_':  ".../.../.../.../###",
	'(':  ".#/#./#./#./.#",
	')':  "#./.#/.#/.#/#.",
	'[':  "##/#./#./#./##",
	']':  "##/.#/.#/.#/##",
	'{':  ".##/.#./#../.#./.##",
	'}':  "##./.#./..#/.#./##.",
	'<':  "..#/.#./#../.#./..#",
	'>':  "#../.#./..#/.#./#..",
	'/':  "..#/..#/.#./#../#..",
	'\\': "#../#../.#./..#/..#",
	'|':  "#/#/#/#/#",
	'&':  ".#../#.#./.#../#.#./.#.#",
	'+':  ".../.#./###/.#.",
	'=':  ".../###/.../###",
	'#':  ".#.#./#####/.#.#./#####/.#.#.",
	'@':  ".##./#.##/#.##/#.../.###",
	'%':  "#.#/..#/.#./#../#.#",
	'*':  ".../#.#/.#./#.#",
	'$':  ".##/##./.#./.##/##.",
	'^':  ".#./#.#",
	'~':  "..../.#.#/#.#.",
}}
