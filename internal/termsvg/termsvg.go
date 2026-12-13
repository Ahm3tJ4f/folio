// Package termsvg draws the screens of a terminal as SVG pictures in a
// window: one screen, or screens that follow each other as an animation.
// The README of folio uses it for its pictures.
package termsvg

import (
	"cmp"
	"fmt"
	"image/color"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// A Style is the look of a cell. The colors are hex strings, or empty for
// the color of the screen.
type Style struct {
	Fg, Bg                                 string
	Bold, Faint, Italic, Underline, Strike bool
}

// A Cell is one cell of a screen. The second cell of a wide character has
// a Width of 0.
type Cell struct {
	Text  string
	Width int
	Style Style
}

// A Screen is a grid of cells with a paper and an ink color. Boxes are
// rounded rectangles under the text.
type Screen struct {
	Width, Height int
	Paper, Ink    string
	Cells         [][]Cell
	Boxes         []Box
}

// A Box is a rounded rectangle over the cells from X, Y, W cells wide and
// H cells high. Fill and Stroke are colors, or empty for none.
type Box struct {
	X, Y, W, H   int
	Fill, Stroke string
}

// Blank returns an empty screen.
func Blank(width, height int, paper, ink string) *Screen {
	s := &Screen{Width: width, Height: height, Paper: paper, Ink: ink, Cells: make([][]Cell, height)}
	for y := range s.Cells {
		s.Cells[y] = make([]Cell, width)
		for x := range s.Cells[y] {
			s.Cells[y][x] = Cell{Text: " ", Width: 1}
		}
	}
	return s
}

// Parse returns the screen that the text with escape sequences draws. Cells
// without a color take the paper and the ink.
func Parse(content string, width, height int, paper, ink color.Color) *Screen {
	s := Blank(width, height, Hex(paper), Hex(ink))
	buf := uv.NewScreenBuffer(width, height)
	uv.NewStyledString(content).Draw(buf, uv.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := buf.CellAt(x, y)
			if c == nil {
				continue
			}
			text := c.Content
			if text == "" && c.Width > 0 {
				text = " "
			}
			st := Style{
				Fg:        Hex(c.Style.Fg),
				Bg:        Hex(c.Style.Bg),
				Bold:      c.Style.Attrs&uv.AttrBold != 0,
				Faint:     c.Style.Attrs&uv.AttrFaint != 0,
				Italic:    c.Style.Attrs&uv.AttrItalic != 0,
				Strike:    c.Style.Attrs&uv.AttrStrikethrough != 0,
				Underline: c.Style.Underline != uv.UnderlineNone,
			}
			if c.Style.Attrs&uv.AttrReverse != 0 {
				fg, bg := cmp.Or(st.Fg, s.Ink), cmp.Or(st.Bg, s.Paper)
				st.Fg, st.Bg = bg, fg
			}
			s.Cells[y][x] = Cell{Text: text, Width: c.Width, Style: st}
		}
	}
	return s
}

// Hex returns the color as #rrggbb, or "" for nil.
func Hex(c color.Color) string {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// Put draws the screen o on s, with its top left cell at x, y. The cells
// of o without a background take the paper of o.
func (s *Screen) Put(x, y int, o *Screen) {
	for oy := range o.Height {
		for ox := range o.Width {
			if y+oy < 0 || y+oy >= s.Height || x+ox < 0 || x+ox >= s.Width {
				continue
			}
			c := o.Cells[oy][ox]
			c.Style.Fg = cmp.Or(c.Style.Fg, o.Ink)
			c.Style.Bg = cmp.Or(c.Style.Bg, o.Paper)
			s.Cells[y+oy][x+ox] = c
		}
	}
}

// Write writes the text at x, y in the style, and returns the column after
// it. The text must have characters of one cell only.
func (s *Screen) Write(x, y int, text string, st Style) int {
	for _, r := range text {
		if y >= 0 && y < s.Height && x >= 0 && x < s.Width {
			s.Cells[y][x] = Cell{Text: string(r), Width: 1, Style: st}
		}
		x++
	}
	return x
}

// Clone returns a copy of the screen.
func (s *Screen) Clone() *Screen {
	c := *s
	c.Boxes = slices.Clone(s.Boxes)
	c.Cells = make([][]Cell, len(s.Cells))
	for y, row := range s.Cells {
		c.Cells[y] = slices.Clone(row)
	}
	return &c
}

// A Frame is a screen that shows for a time. Under the screen, Note is a
// short text at the left, and Caption shows the keys that were pressed, in
// keycaps at the right.
type Frame struct {
	Screen   *Screen
	Duration time.Duration
	Note     string
	Caption  string
}

// A Picture is a window with a title that shows one or more frames. A
// bare picture has no title bar.
type Picture struct {
	Title    string
	Label    string // the text for screen readers
	Frames   []Frame
	FontSize float64 // the default is 13
	Bare     bool
}

// The measures of a picture, in units of the font size.
const (
	cellWidth  = 0.6  // the width of a cell
	lineHeight = 1.4  // the height of a line
	baseline   = 1.02 // the baseline of the text below the top of its line
	padX       = 1.1  // the space at the left and the right of the screen
	titleBar   = 2.6  // the height of the title bar
	padBottom  = 1.0  // the space below the screen
	captionBar = 2.4  // the height of the caption
)

// WriteSVG writes the picture as SVG. A picture with more than one frame
// is an animation that loops.
func (p Picture) WriteSVG(w io.Writer) error {
	if len(p.Frames) == 0 {
		return fmt.Errorf("unable to draw %q: no frames", p.Title)
	}
	fs := p.FontSize
	if fs == 0 {
		fs = 13
	}
	first := p.Frames[0].Screen
	captions := slices.ContainsFunc(p.Frames, func(f Frame) bool { return f.Caption != "" || f.Note != "" })
	// A line height of whole pixels keeps the rows of backgrounds without
	// gaps between them.
	cw, lh := fs*cellWidth, math.Round(fs*lineHeight)
	width := 2*fs*padX + float64(first.Width)*cw
	bar := fs * titleBar
	if p.Bare {
		bar = fs * padBottom
	}
	height := bar + float64(first.Height)*lh + fs*padBottom
	if captions {
		height += fs * captionBar
	}

	d := &drawing{fs: fs, cw: cw, lh: lh, width: width, height: height, top: bar, bare: p.Bare, title: p.Title, classes: map[string]string{}}
	frames := merge(p.Frames)
	groups := make([]string, len(frames))
	for i, f := range frames {
		groups[i] = d.frame(f, captions)
	}

	// Frames that look the same share one group, which shows at each of
	// their times.
	type span struct{ start, end time.Duration }
	var order []string
	spans := map[string][]span{}
	var total time.Duration
	for i, f := range frames {
		if _, ok := spans[groups[i]]; !ok {
			order = append(order, groups[i])
		}
		spans[groups[i]] = append(spans[groups[i]], span{total, total + f.Duration})
		total += f.Duration
	}

	var css strings.Builder
	css.WriteString(`text{font-family:ui-monospace,SFMono-Regular,"SF Mono",Menlo,Consolas,"Liberation Mono","DejaVu Sans Mono",monospace;white-space:pre}`)
	keys := make([]string, 0, len(d.classes))
	for k := range d.classes {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(d.classes[a], d.classes[b]) })
	for _, k := range keys {
		fmt.Fprintf(&css, ".%s{%s}", d.classes[k], k)
	}
	if len(order) > 1 {
		pct := func(t time.Duration) string { return trim(fmt.Sprintf("%.3f", 100*float64(t)/float64(total))) }
		for i, g := range order {
			fmt.Fprintf(&css, ".f%d{opacity:0;animation:k%d %dms step-end infinite}@keyframes k%d{0%%{opacity:0}", i, i, total.Milliseconds(), i)
			for _, s := range spans[g] {
				fmt.Fprintf(&css, "%s%%{opacity:1}", pct(s.start))
				if s.end < total {
					fmt.Fprintf(&css, "%s%%{opacity:0}", pct(s.end))
				}
			}
			css.WriteString("}")
		}
	}

	label := cmp.Or(p.Label, p.Title)
	var out strings.Builder
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s" role="img" aria-label="%s">`+"\n",
		num(width), num(height), num(width), num(height), escape(label))
	fmt.Fprintf(&out, "<style>%s</style>\n", css.String())
	for i, g := range order {
		if len(order) > 1 {
			fmt.Fprintf(&out, `<g class="f%d">`, i)
		} else {
			out.WriteString("<g>")
		}
		out.WriteString(g)
		out.WriteString("</g>\n")
	}
	out.WriteString("</svg>\n")
	if _, err := io.WriteString(w, out.String()); err != nil {
		return fmt.Errorf("unable to write the picture: %w", err)
	}
	return nil
}

// merge joins frames in a row that look the same into one longer frame.
func merge(frames []Frame) []Frame {
	var out []Frame
	for _, f := range frames {
		if n := len(out); n > 0 && out[n-1].Caption == f.Caption && out[n-1].Note == f.Note && same(out[n-1].Screen, f.Screen) {
			out[n-1].Duration += f.Duration
			continue
		}
		out = append(out, f)
	}
	return out
}

// same reports whether two screens look the same.
func same(a, b *Screen) bool {
	if a.Width != b.Width || a.Height != b.Height || a.Paper != b.Paper || a.Ink != b.Ink || !slices.Equal(a.Boxes, b.Boxes) {
		return false
	}
	for y := range a.Cells {
		if !slices.Equal(a.Cells[y], b.Cells[y]) {
			return false
		}
	}
	return true
}

// A drawing holds the measures of a picture and the classes of its styles.
type drawing struct {
	fs, cw, lh    float64
	width, height float64
	top           float64 // the top of the screen
	bare          bool    // no title bar
	title         string
	classes       map[string]string // CSS declarations -> class name
}

// class returns the name of the class with the CSS declarations.
func (d *drawing) class(decl string) string {
	if c, ok := d.classes[decl]; ok {
		return c
	}
	c := fmt.Sprintf("s%d", len(d.classes))
	d.classes[decl] = c
	return c
}

// frame returns the SVG of one frame: the window, the screen, and the
// caption.
func (d *drawing) frame(f Frame, captions bool) string {
	s := f.Screen
	var b strings.Builder
	top := d.top
	left := d.fs * padX

	// The window, the title bar, and its three buttons.
	fmt.Fprintf(&b, `<rect width="%s" height="%s" rx="10" fill="%s"/>`, num(d.width), num(d.height), s.Paper)
	if !d.bare {
		d.titleBar(&b, s)
	}

	// The boxes, under the cells.
	for _, box := range s.Boxes {
		fill, stroke := cmp.Or(box.Fill, "none"), ""
		if box.Stroke != "" {
			stroke = fmt.Sprintf(` stroke="%s" stroke-width="1"`, box.Stroke)
		}
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" rx="8" fill="%s"%s/>`,
			num(left+float64(box.X)*d.cw+0.5), num(top+float64(box.Y)*d.lh+0.5), num(float64(box.W)*d.cw-1), num(float64(box.H)*d.lh-1), fill, stroke)
	}
	d.cells(&b, s, left, top)

	if f.Caption != "" && captions {
		d.caption(&b, f.Caption, s)
	}
	if f.Note != "" && captions {
		fmt.Fprintf(&b, `<text x="%s" y="%s" class="%s">%s</text>`,
			num(left), num(d.height-d.fs*captionBar/2-d.fs*0.05), d.class(fmt.Sprintf("fill:%s;font-size:%spx;font-style:italic", mix(s.Ink, s.Paper, 0.7), num(d.fs))), escape(f.Note))
	}
	return b.String()
}

// titleBar draws the title bar: a line under it, its three buttons, and
// the title.
func (d *drawing) titleBar(b *strings.Builder, s *Screen) {
	top := d.top
	left := d.fs * padX
	line := mix(s.Ink, s.Paper, 0.12)
	fmt.Fprintf(b, `<rect y="%s" width="%s" height="1" fill="%s"/>`, num(top-d.fs*0.5), num(d.width), line)
	for i, c := range []string{"#ff5f57", "#febc2e", "#28c840"} {
		fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, num(left+d.fs*0.5+float64(i)*d.fs*1.5), num(top/2-d.fs*0.25), num(d.fs*0.45), c)
	}
	if d.title != "" {
		fmt.Fprintf(b, `<text x="%s" y="%s" text-anchor="middle" class="%s">%s</text>`,
			num(d.width/2), num(top/2+d.fs*0.1), d.class(fmt.Sprintf("fill:%s;font-size:%spx", mix(s.Ink, s.Paper, 0.55), num(d.fs*0.92))), escape(d.title))
	}
}

// cells draws the backgrounds and the text of the cells of the screen.
func (d *drawing) cells(b *strings.Builder, s *Screen, left, top float64) {
	// The backgrounds of the cells: runs of cells in a row, joined with the
	// same runs in the rows below.
	type run struct {
		x, end, y, rows int
		bg              string
	}
	var open, done []run
	for y, row := range s.Cells {
		var next []run
		for x := 0; x < len(row); {
			bg := row[x].Style.Bg
			end := x + 1
			for end < len(row) && row[end].Style.Bg == bg {
				end++
			}
			if bg != "" && bg != s.Paper {
				r := run{x: x, end: end, y: y, rows: 1, bg: bg}
				for i, o := range open {
					if o.x == x && o.end == end && o.bg == bg {
						r.y, r.rows = o.y, o.rows+1
						open[i].rows = 0
						break
					}
				}
				next = append(next, r)
			}
			x = end
		}
		for _, o := range open {
			if o.rows > 0 {
				done = append(done, o)
			}
		}
		open = next
	}
	done = append(done, open...)
	for _, r := range done {
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" shape-rendering="crispEdges"/>`,
			num(left+float64(r.x)*d.cw), num(top+float64(r.y)*d.lh), num(float64(r.end-r.x)*d.cw), num(float64(r.rows)*d.lh), r.bg)
	}

	// Block elements are shapes, not text: the glyphs of a font do not
	// fill the height of a line, and would leave gaps between the rows.
	for y, row := range s.Cells {
		for x := 0; x < len(row); {
			shape, ok := blocks[row[x].Text]
			if !ok {
				x++
				continue
			}
			fg := cmp.Or(row[x].Style.Fg, s.Ink)
			end := x + 1
			for shape[2] == 1 && end < len(row) && row[end].Text == row[x].Text && cmp.Or(row[end].Style.Fg, s.Ink) == fg {
				end++
			}
			fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" shape-rendering="crispEdges"/>`,
				num(left+(float64(x)+shape[0])*d.cw), num(top+(float64(y)+shape[1])*d.lh),
				num((float64(end-x)-1+shape[2])*d.cw), num(shape[3]*d.lh), fg)
			x = end
		}
	}

	// The text, a run of cells of one style at a time. Each run gets the
	// width of its cells, so the columns line up in any font.
	for y, row := range s.Cells {
		for x := 0; x < len(row); {
			st := row[x].Style
			st.Bg = ""
			var text strings.Builder
			end := x
			for end < len(row) {
				c := row[end]
				cs := c.Style
				cs.Bg = ""
				if cs != st {
					break
				}
				switch _, block := blocks[c.Text]; {
				case block:
					text.WriteString(" ")
				case c.Width > 0:
					text.WriteString(c.Text)
				}
				end++
			}
			t := text.String()
			if strings.TrimSpace(t) != "" || ((st.Underline || st.Strike) && t != "") {
				// Spaces at the ends of the run take no part.
				lead := len(t) - len(strings.TrimLeft(t, " "))
				trail := len(t) - len(strings.TrimRight(t, " "))
				if st.Underline || st.Strike {
					lead, trail = 0, 0
				}
				body := t[lead : len(t)-trail]
				cells := (end - x) - lead - trail
				fmt.Fprintf(b, `<text x="%s" y="%s" textLength="%s" lengthAdjust="spacingAndGlyphs" class="%s">%s</text>`,
					num(left+float64(x+lead)*d.cw), num(top+float64(y)*d.lh+d.fs*baseline), num(float64(cells)*d.cw), d.class(d.decl(st, s)), escape(body))
			}
			x = end
		}
	}
}

// blocks gives the shape of each block element: its left, its top, its
// width, and its height, as parts of a cell.
var blocks = map[string][4]float64{
	"█": {0, 0, 1, 1},
	"▀": {0, 0, 1, 0.5},
	"▄": {0, 0.5, 1, 0.5},
	"▌": {0, 0, 0.5, 1},
	"▐": {0.5, 0, 0.5, 1},
}

// decl returns the CSS declarations of a style of text.
func (d *drawing) decl(st Style, s *Screen) string {
	parts := []string{"fill:" + cmp.Or(st.Fg, s.Ink)}
	if st.Bold {
		parts = append(parts, "font-weight:700")
	}
	if st.Italic {
		parts = append(parts, "font-style:italic")
	}
	if st.Faint {
		parts = append(parts, "fill-opacity:.6")
	}
	switch {
	case st.Underline && st.Strike:
		parts = append(parts, "text-decoration:underline line-through")
	case st.Underline:
		parts = append(parts, "text-decoration:underline")
	case st.Strike:
		parts = append(parts, "text-decoration:line-through")
	}
	parts = append(parts, "font-size:"+num(d.fs)+"px")
	return strings.Join(parts, ";")
}

// caption draws the caption under the screen: words in keycaps, at the
// right of the window.
func (d *drawing) caption(b *strings.Builder, caption string, s *Screen) {
	words := strings.Fields(caption)
	fs := d.fs * 0.9
	cw := fs * cellWidth
	h := fs * 1.7
	y := d.height - d.fs*captionBar + (d.fs*captionBar-h)/2 - d.fs*0.2
	right := d.width - d.fs*padX
	widths := make([]float64, len(words))
	total := 0.0
	for i, w := range words {
		widths[i] = float64(len([]rune(w)))*cw + fs*1.2
		total += widths[i] + fs*0.4
	}
	x := right - total + fs*0.4
	keycap := mix(s.Ink, s.Paper, 0.14)
	ink := d.class(fmt.Sprintf("fill:%s;font-size:%spx", mix(s.Ink, s.Paper, 0.85), num(fs)))
	for i, w := range words {
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" rx="4" fill="%s"/>`, num(x), num(y), num(widths[i]), num(h), keycap)
		fmt.Fprintf(b, `<text x="%s" y="%s" text-anchor="middle" class="%s">%s</text>`, num(x+widths[i]/2), num(y+h*0.68), ink, escape(w))
		x += widths[i] + fs*0.4
	}
}

// mix returns the color a mixed with the color b: f of a, and the rest of b.
func mix(a, b string, f float64) string {
	var ar, ag, ab, br, bg, bb int
	if _, err := fmt.Sscanf(a, "#%02x%02x%02x", &ar, &ag, &ab); err != nil {
		return a
	}
	if _, err := fmt.Sscanf(b, "#%02x%02x%02x", &br, &bg, &bb); err != nil {
		return a
	}
	m := func(x, y int) int { return int(float64(x)*f + float64(y)*(1-f) + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", m(ar, br), m(ag, bg), m(ab, bb))
}

// num returns the number with at most one decimal.
func num(f float64) string {
	return trim(fmt.Sprintf("%.1f", f))
}

// trim drops the zeros at the end of a decimal number.
func trim(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// escape escapes the text for XML.
func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
