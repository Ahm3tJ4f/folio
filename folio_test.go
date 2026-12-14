package folio

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/yuin/goldmark/ast"
)

// readTestdata returns the content of a file in the testdata directory.
func readTestdata(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestRenderGolden checks the pages of the test documents, as plain text
// and in colors, in a wide and in a narrow column.
func TestRenderGolden(t *testing.T) {
	tt := []struct {
		name string
		opts []Option
	}{
		{"plain", []Option{WithWidth(72), WithColorProfile(NoTTY)}},
		{"color", []Option{WithWidth(72), WithColorProfile(TrueColor), WithTitle("document.md")}},
		{"narrow", []Option{WithWidth(34), WithColorProfile(NoTTY)}},
		{"light-256", []Option{WithWidth(60), WithColorProfile(ANSI256), WithThemeName("one-light"), WithLinks(LinksHyperlink)}},
	}
	for _, doc := range []string{"sample", "elements", "kitchen"} {
		source := readTestdata(t, doc+".md")
		for _, v := range tt {
			t.Run(doc+"/"+v.name, func(t *testing.T) {
				page, err := Render(source, v.opts...)
				if err != nil {
					t.Fatal(err)
				}
				for i, line := range page.Lines {
					if w := ansi.StringWidth(line); w > page.Width {
						t.Errorf("line %d is %d cells wide, expected at most %d: %q", i+1, w, page.Width, ansi.Strip(line))
					}
				}
				golden.RequireEqual(t, page.String())
			})
		}
	}
}

// TestRenderWidths checks that no line of a page is wider than the page,
// in any width, and that the renderer does not fail in a column that is
// too narrow for the document.
func TestRenderWidths(t *testing.T) {
	for _, doc := range []string{"sample", "elements", "kitchen"} {
		source := readTestdata(t, doc+".md")
		for width := 1; width <= 120; width++ {
			if width > 30 && width%7 != 0 {
				continue
			}
			page, err := Render(source, WithWidth(width), WithColorProfile(TrueColor), WithPaper(true))
			if err != nil {
				t.Fatalf("%s at width %d: %v", doc, width, err)
			}
			for i, line := range page.Lines {
				if w := ansi.StringWidth(line); w > width {
					t.Errorf("%s at width %d: line %d is %d cells wide: %q", doc, width, i+1, w, ansi.Strip(line))
				}
			}
		}
	}
}

// TestRenderPlain checks that a page for a pipe has no escape sequences.
func TestRenderPlain(t *testing.T) {
	for _, doc := range []string{"sample", "elements", "kitchen"} {
		out, err := RenderString(string(readTestdata(t, doc+".md")), WithColorProfile(NoTTY))
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsRune(out, '\x1b') {
			t.Errorf("%s: expected no escape sequences in plain text", doc)
		}
	}
}

// TestRenderElements checks how single elements look as plain text.
func TestRenderElements(t *testing.T) {
	tt := []struct {
		name     string
		markdown string
		opts     []Option
		want     string
	}{
		{name: "paragraph wraps", markdown: "one two three four five six", opts: []Option{WithWidth(20)}, want: "one two three four\nfive six\n"},
		{name: "soft break is a space", markdown: "one\ntwo", want: "one two\n"},
		{name: "hard break", markdown: "one  \ntwo", want: "one\ntwo\n"},
		{name: "code span", markdown: "run `go test`", want: "run `go test`\n"},
		{name: "link", markdown: "[text](https://a.b)", want: "text https://a.b\n"},
		{name: "link hidden", markdown: "[text](https://a.b)", opts: []Option{WithLinks(LinksHidden)}, want: "text\n"},
		{name: "link that shows its address", markdown: "<https://a.b>", want: "https://a.b\n"},
		{name: "image", markdown: "![a cat](cat.png)", want: "▣ a cat\n"},
		{name: "emoji", markdown: ":rocket:", want: "🚀\n"},
		{name: "no emoji", markdown: ":rocket:", opts: []Option{WithEmoji(false)}, want: ":rocket:\n"},
		{name: "heading one", markdown: "# Title", want: "# Title\n"},
		{name: "bullets", markdown: "- a\n- b\n  - c", want: "• a\n• b\n   ◦ c\n"},
		{name: "numbers", markdown: "9. a\n10. b", want: " 9. a\n10. b\n"},
		{name: "tasks", markdown: "- [x] a\n- [ ] b", want: "✓ a\n○ b\n"},
		{name: "quote", markdown: "> a\n> b", want: "▎ a b\n"},
		{name: "rule", markdown: "a\n\n---\n\nb", opts: []Option{WithWidth(9)}, want: "a\n\n·   ◆   ·\n\nb\n"},
		{name: "html comment", markdown: "a\n\n<!-- hidden -->\n\nb", want: "a\n\nb\n"},
		{name: "html inline", markdown: "a <b>b</b> <br> c", want: "a b\nc\n"},
		{name: "front matter", markdown: "---\ntitle: x\n---\n\ntext", want: "text\n"},
		{name: "tab in code", markdown: "```\n\ta\n```", opts: []Option{WithTabWidth(2)}, want: "    a\n"},
		{name: "wide letters", markdown: "日本語のテキスト", opts: []Option{WithWidth(8)}, want: "日本語の\nテキスト\n"},
		{name: "long word", markdown: "abcdefghijklmnop", opts: []Option{WithWidth(6)}, want: "abcdef\nghijkl\nmnop\n"},
		{name: "empty", markdown: "", want: ""},
		{name: "html that closes itself", markdown: "<p>one <svg/> two</p>\n\nthree", want: "one two\n\nthree\n"},
		{name: "narrow list", markdown: "- some long text", opts: []Option{WithWidth(4)}, want: "•\nsome\nlong\ntext\n"},
	}
	for _, v := range tt {
		t.Run(v.name, func(t *testing.T) {
			opts := append([]Option{WithColorProfile(NoTTY)}, v.opts...)
			got, err := RenderString(v.markdown, opts...)
			if err != nil {
				t.Fatal(err)
			}
			if got != v.want {
				t.Errorf("expected %q, got %q", v.want, got)
			}
		})
	}
}

// TestPageSourceLines checks that each line of a page knows the line of
// the source that it shows, so that a pager can open an editor there.
func TestPageSourceLines(t *testing.T) {
	source := "# One\n\nfirst paragraph\n\n## Two\n\n- item\n- other\n"
	page, err := Render([]byte(source), WithColorProfile(NoTTY))
	if err != nil {
		t.Fatal(err)
	}
	last := 0
	for i := range page.Lines {
		line := page.SourceLine(i)
		if line < last {
			t.Errorf("line %d of the page shows line %d of the source, which is before line %d", i, line, last)
		}
		last = line
	}
	for _, v := range []struct {
		text string
		line int
	}{{"first paragraph", 3}, {"Two", 5}, {"other", 8}} {
		found := false
		for i, line := range page.Lines {
			if strings.Contains(line, v.text) {
				found = true
				if got := page.SourceLine(i); got != v.line {
					t.Errorf("expected %q to show line %d of the source, got %d", v.text, v.line, got)
				}
				if got := page.LineOf(v.line); got > i {
					t.Errorf("expected LineOf(%d) to be at most %d, got %d", v.line, i, got)
				}
			}
		}
		if !found {
			t.Errorf("expected the page to show %q", v.text)
		}
	}
}

// TestRenderSection checks that a section renders alone, with the notes
// that it refers to.
func TestRenderSection(t *testing.T) {
	source := "# Top\n\nintro\n\n## Usage\n\nrun it[^1]\n\n## Other\n\nmore\n\n[^1]: A note.\n"
	doc := Parse([]byte(source))
	section, err := doc.Section("usage")
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(WithColorProfile(NoTTY), WithWidth(40))
	if err != nil {
		t.Fatal(err)
	}
	page, err := r.RenderDocument(section)
	if err != nil {
		t.Fatal(err)
	}
	got := page.String()
	for _, want := range []string{"Usage", "run it¹", "A note."} {
		if !strings.Contains(got, want) {
			t.Errorf("expected the section to show %q, got:\n%s", want, got)
		}
	}
	for _, not := range []string{"intro", "Other", "more"} {
		if strings.Contains(got, not) {
			t.Errorf("expected the section not to show %q, got:\n%s", not, got)
		}
	}
	if line := page.SourceLine(0); line != 5 {
		t.Errorf("expected the page to start at line 5 of the source, got %d", line)
	}
}

// TestCustomRenderers checks the functions that draw blocks, inline
// elements, and code blocks for the caller.
func TestCustomRenderers(t *testing.T) {
	source := "# Title\n\nsome *soft* words\n\n```mermaid\ngraph TD\n```\n\n```go\nx := 1\n```\n"
	out, err := RenderString(source,
		WithColorProfile(NoTTY),
		WithBlock(ast.KindHeading, func(ctx *Context, n ast.Node) ([]string, bool) {
			return []string{"== " + strings.ToUpper(ctx.Text(n)) + " =="}, true
		}),
		WithInline(ast.KindEmphasis, func(ctx *Context, n ast.Node) []Span {
			return []Span{{Text: "_" + ctx.Text(n) + "_"}}
		}),
		WithCodeBlock("Mermaid", func(_ *Context, block CodeBlock) ([]string, bool) {
			return []string{"[diagram: " + strings.TrimSpace(block.Code) + "]"}, true
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"== TITLE ==", "some _soft_ words", "[diagram: graph TD]", "x := 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in:\n%s", want, out)
		}
	}

	// An error of a custom renderer is reported, and the rest of the page
	// is still there.
	failure := errors.New("no diagram tool")
	page, err := Render([]byte(source), WithColorProfile(NoTTY),
		WithCodeBlock("mermaid", func(ctx *Context, _ CodeBlock) ([]string, bool) {
			ctx.Fail(failure)
			return nil, false
		}))
	if !errors.Is(err, failure) {
		t.Errorf("expected the error of the custom renderer, got %v", err)
	}
	if page == nil || !strings.Contains(page.String(), "graph TD") {
		t.Error("expected the page to show the code block in the standard way")
	}
}

// TestRendererWith checks that a renderer made from another one keeps its
// options, and that the first one does not change.
func TestRendererWith(t *testing.T) {
	r, err := New(WithThemeName("gruvbox-dark"), WithWidth(50), WithColorProfile(TrueColor))
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := r.With(WithWidth(30))
	if err != nil {
		t.Fatal(err)
	}
	if r.Width() != 50 || narrow.Width() != 30 {
		t.Errorf("expected widths 50 and 30, got %d and %d", r.Width(), narrow.Width())
	}
	if got := narrow.Theme().Name; got != "Gruvbox Dark" {
		t.Errorf("expected the theme to stay, got %q", got)
	}
	if _, err := r.With(WithThemeName("no-such-theme")); !errors.Is(err, ErrThemeNotFound) {
		t.Errorf("expected ErrThemeNotFound, got %v", err)
	}
	if got := r.Color("paper"); got != "#282828" {
		t.Errorf("expected the paper of Gruvbox Dark, got %q", got)
	}
	if got := r.Styled("x", Style{Bold: true}); got != "\x1b[1mx\x1b[m" {
		t.Errorf("expected bold text, got %q", got)
	}
}

// BenchmarkRender measures how long a renderer takes to set a document as
// a page: parsing, highlighting, and layout.
func BenchmarkRender(b *testing.B) {
	for _, doc := range []string{"sample", "kitchen"} {
		source := readTestdata(b, doc+".md")
		r, err := New(WithColorProfile(TrueColor))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(doc, func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := r.Render(source); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkRenderAgain measures how long it takes to set a parsed document
// as a page again, as a pager does when the width of the screen changes.
func BenchmarkRenderAgain(b *testing.B) {
	source := bytes.Repeat(readTestdata(b, "kitchen.md"), 20)
	r, err := New(WithColorProfile(TrueColor))
	if err != nil {
		b.Fatal(err)
	}
	doc := r.Parse(source)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		narrow, err := r.With(WithWidth(60 + i%20))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := narrow.RenderDocument(doc); err != nil {
			b.Fatal(err)
		}
	}
}

// ExampleRenderString shows the shortest way to render markdown.
func ExampleRenderString() {
	out, _ := RenderString("# Hello\n\nSome *markdown* with `code`.", WithColorProfile(NoTTY))
	fmt.Print(out)
	// Output:
	// # Hello
	//
	// Some markdown with `code`.
}

// TestRendererConcurrent checks that goroutines can render with one
// renderer, and make renderers from it, at the same time. Run it with
// -race.
func TestRendererConcurrent(t *testing.T) {
	source := readTestdata(t, "kitchen.md")
	r, err := New(WithColorProfile(TrueColor), WithCodeBlock("go", func(*Context, CodeBlock) ([]string, bool) {
		return nil, false
	}))
	if err != nil {
		t.Fatal(err)
	}
	want, err := r.Render(source)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan string)
	for i := range 8 {
		go func() {
			if i%2 == 0 {
				other, err := r.With(WithBlock(ast.KindHeading, func(*Context, ast.Node) ([]string, bool) {
					return []string{"heading"}, true
				}), WithExtensions())
				if err != nil {
					done <- err.Error()
					return
				}
				_, _ = other.Render(source)
			}
			page, err := r.Render(source)
			if err != nil {
				done <- err.Error()
				return
			}
			done <- page.String()
		}()
	}
	for range 8 {
		if got := <-done; got != want.String() {
			t.Error("expected each goroutine to get the same page")
		}
	}
}

// TestNoControlCharacters checks that a document cannot send escape
// sequences of its own to the terminal: not in text, not in the address
// of a hyperlink, and not in its outline.
func TestNoControlCharacters(t *testing.T) {
	source := "# a\x1b]0;title\x07b\n\n[x](<http://a\x1b]0;t\x07b>) <a href=\"y&#7;&#27;]0;t&#7;\">z</a>\n"
	for _, h := range Parse([]byte(source)).Outline() {
		if strings.ContainsAny(h.Text, "\x1b\x07") {
			t.Errorf("expected no control characters in the outline, got %q", h.Text)
		}
	}

	plain, err := RenderString(source, WithColorProfile(NoTTY))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(plain, "\x1b\x07") {
		t.Errorf("expected no control characters in plain text, got %q", plain)
	}

	out, err := RenderString(source, WithColorProfile(TrueColor), WithLinks(LinksHyperlink))
	if err != nil {
		t.Fatal(err)
	}
	// Each hyperlink is an OSC 8 sequence that ends with BEL. The address
	// in it must have no BEL or ESC of its own.
	for _, seq := range strings.Split(out, "\x1b]8;;")[1:] {
		uri, _, ok := strings.Cut(seq, "\x07")
		if !ok || strings.ContainsRune(uri, '\x1b') {
			t.Errorf("expected a clean hyperlink, got %q", seq)
		}
	}
	if strings.Contains(out, "\x1b]0;") {
		t.Errorf("expected no sequence that sets the title, got %q", out)
	}
}

// TestFootnoteSourceLines checks that the lines of a page stay in the
// order of the source when a footnote is defined in the middle of the
// document, so that LineOf finds the headings after it.
func TestFootnoteSourceLines(t *testing.T) {
	source := "# One\n\nText[^1].\n\n[^1]: The note.\n\n## Two\n\nMore.\n\n## Three\n\nEnd.\n"
	page, err := Render([]byte(source), WithColorProfile(NoTTY))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(page.Lines); i++ {
		if page.SourceLine(i) < page.SourceLine(i-1) {
			t.Fatalf("line %d of the page shows line %d of the source, after line %d", i, page.SourceLine(i), page.SourceLine(i-1))
		}
	}
	for _, v := range []struct {
		text string
		line int
	}{{"Two", 7}, {"Three", 11}} {
		// The blank lines above a heading belong to the heading.
		i := page.LineOf(v.line)
		for i < len(page.Lines)-1 && strings.TrimSpace(page.Lines[i]) == "" {
			i++
		}
		if !strings.Contains(page.Lines[i], v.text) {
			t.Errorf("expected LineOf(%d) to show %q, got %q", v.line, v.text, page.Lines[i])
		}
	}
}

// TestColumn checks where the layout of a theme puts the text column on
// screens of a few widths.
func TestColumn(t *testing.T) {
	tt := []struct {
		name                         string
		patch                        string
		screen, limit, width, margin int
	}{
		{"centered", `{}`, 100, 78, 78, 11},
		{"narrow screen", `{}`, 60, 78, 54, 3},
		{"wide margin", `{"layout": {"margin": 10}}`, 90, 78, 70, 10},
		{"at the left", `{"layout": {"align": "left", "margin": 4}}`, 120, 78, 78, 4},
		{"no margin", `{"layout": {"align": "left", "margin": 0}}`, 60, 78, 60, 0},
		{"tiny screen", `{"layout": {"margin": 30}}`, 40, 78, MinMeasure, 10},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			theme, err := DefaultTheme(Dark).Patch([]byte(tc.patch))
			if err != nil {
				t.Fatal(err)
			}
			r, err := New(WithTheme(theme))
			if err != nil {
				t.Fatal(err)
			}
			width := r.Measure(tc.screen, tc.limit)
			if margin := r.Margin(tc.screen, width); width != tc.width || margin != tc.margin {
				t.Errorf("expected a column of %d cells at %d, got %d cells at %d", tc.width, tc.margin, width, margin)
			}
		})
	}
	if Measure(100, 78) != 78 || Margin(100, 78) != 11 {
		t.Error("expected the functions of the package to keep the standard layout")
	}
}

// TestPageMargins checks the blank lines that the layout puts above and
// below the page, and that the lines of the source still map to the page.
func TestPageMargins(t *testing.T) {
	theme, err := DefaultTheme(Dark).Patch([]byte(`{"layout": {"margin_top": 2, "margin_bottom": 3}}`))
	if err != nil {
		t.Fatal(err)
	}
	page, err := Render([]byte("# Title\n\nText.\n"), WithTheme(theme), WithColorProfile(NoTTY), WithMargin(1))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "", "# Title", "", "Text.", "", "", "", ""}
	if strings.Join(page.Lines, "|") != strings.Join(want, "|") {
		t.Errorf("expected %q, got %q", want, page.Lines)
	}
	// The margin above belongs to the first line of the source, and the
	// blank line before a block to the block.
	if got := page.LineOf(3); got != 4 || page.Lines[got+1] != "Text." {
		t.Errorf("expected line 3 of the source at line 4 of the page, got %d", got)
	}
}

// TestSpacing checks the blank lines that the layout and the headings put
// between blocks: between paragraphs, between other blocks, after a
// heading, and between the items of a loose list.
func TestSpacing(t *testing.T) {
	// The definition of a link between the paragraphs shows nothing, and
	// does not change the space between them.
	const doc = "## Part\n\nOne.\n\n[x]: https://example.com\n\nTwo.\n\n- A\n\n- B\n\n> Quote.\n>\n> More.\n"
	render := func(patch string) string {
		t.Helper()
		theme, err := DefaultTheme(Dark).Patch([]byte(patch))
		if err != nil {
			t.Fatal(err)
		}
		out, err := RenderString(doc, WithTheme(theme), WithColorProfile(NoTTY), WithWidth(40))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Split(strings.TrimRight(out, "\n"), "\n"), "|")
	}
	for patch, want := range map[string]string{
		`{"h2": {"rule": "none"}}`: "## Part||One.||Two.||• A||• B||▎ Quote.|▎|▎ More.",
		`{"layout": {"paragraph_spacing": 0}, "h2": {"rule": "none", "space_after": 0}}`: "## Part|One.|Two.||• A||• B||▎ Quote.|▎ More.",
		`{"layout": {"block_spacing": 2}, "h2": {"rule": "none", "space_after": 3}}`:     "## Part||||One.||Two.|||• A|||• B|||▎ Quote.|▎|▎ More.",
	} {
		if got := render(patch); got != want {
			t.Errorf("%s:\nexpected %q\n     got %q", patch, want, got)
		}
	}
}

// TestParagraphIndent checks that the first line of a paragraph that
// follows another one moves to the right, and no other first line does.
func TestParagraphIndent(t *testing.T) {
	theme, err := DefaultTheme(Dark).Patch([]byte(`{"layout": {"paragraph_indent": 3, "paragraph_spacing": 0}, "h2": {"rule": "none"}}`))
	if err != nil {
		t.Fatal(err)
	}
	const doc = "## Part\n\nThe first paragraph has no indent.\n\nThe second one has an indent, and its next lines do not.\n\n- A list item.\n\nA paragraph after a list.\n"
	out, err := RenderString(doc, WithTheme(theme), WithColorProfile(NoTTY), WithWidth(30))
	if err != nil {
		t.Fatal(err)
	}
	want := `## Part

The first paragraph has no
indent.
   The second one has an
indent, and its next lines do
not.

• A list item.

A paragraph after a list.
`
	if out != want {
		t.Errorf("expected:\n%s\ngot:\n%s", want, out)
	}
}

// TestJustify checks that justified lines reach both edges of the column,
// that the last line of a paragraph and a line that would need too much
// space keep their length, and that a space in code keeps its width.
func TestJustify(t *testing.T) {
	theme, err := DefaultTheme(Dark).Patch([]byte(`{"layout": {"justify": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	const doc = "A justified paragraph fills the column from edge to edge, and only its last line is short.\n\n" +
		"See `two spaces` in the code of a line, and then the docs.\n\n" +
		"Read it at https://example.com/a/very/long/address/that/does/not/fit\n\n" +
		"A line that ends with a break  \nstays short.\n"
	out, err := RenderString(doc, WithTheme(theme), WithColorProfile(NoTTY), WithWidth(32))
	if err != nil {
		t.Fatal(err)
	}
	// The space in the code keeps its width, though the spaces around it
	// get wider. "Read it at" would need spaces of more than three cells,
	// so it stays short.
	want := `A  justified paragraph fills the
column from edge  to  edge,  and
only its last line is short.

See  ` + "`two spaces`" + ` in the code of
a line, and then the docs.

Read it at
https://example.com/a/very/long/
address/that/does/not/fit

A line that ends with a break
stays short.
`
	if out != want {
		t.Errorf("expected:\n%s\ngot:\n%s", want, out)
	}
}

// TestBand checks that a band keeps its background behind the styles of
// the line, and that it does nothing without a color.
func TestBand(t *testing.T) {
	r, err := New(WithColorProfile(TrueColor))
	if err != nil {
		t.Fatal(err)
	}
	line := r.Styled("Title", Style{Color: "accent", Bold: true}) + " rest"
	band := r.Band(line, 12, "panel")
	if w := ansi.StringWidth(band); w != 12 {
		t.Errorf("expected a band of 12 cells, got %d", w)
	}
	bg := cstyle{bg: r.c.color("panel")}.sgr(TrueColor)
	if !strings.HasPrefix(band, bg) || !strings.Contains(band, resetSGR+bg+" rest") {
		t.Errorf("expected the background after each reset, got %q", band)
	}
	if got := r.Band(line, 12, ""); got != line {
		t.Errorf("expected no band without a color, got %q", got)
	}
	plain, err := New(WithColorProfile(NoTTY))
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.Band("Title", 12, "panel"); got != "Title" {
		t.Errorf("expected no band without colors, got %q", got)
	}
}

// TestBigHeadings checks the headings in big letters, and the headings
// that stay at the normal size.
func TestBigHeadings(t *testing.T) {
	theme, err := DefaultTheme(Dark).Patch([]byte(`{"h1": {"size": "huge"}, "h2": {"size": "large"}}`))
	if err != nil {
		t.Fatal(err)
	}
	render := func(markdown string, profile ColorProfile) *Page {
		t.Helper()
		r, err := New(WithTheme(theme), WithColorProfile(profile), WithWidth(40))
		if err != nil {
			t.Fatal(err)
		}
		page, err := r.Render([]byte(markdown))
		if err != nil {
			t.Fatal(err)
		}
		return page
	}

	page := render("# Title\n\nText.\n\n## Part one\n\nMore.\n", TrueColor)
	title, ok := page.BigHeadingAt(0)
	if !ok || title.Text != "Title" || title.Last-title.First != 3 {
		t.Fatalf("expected Title in 4 lines of big letters, got %+v and %t", title, ok)
	}
	if !strings.Contains(ansi.Strip(title.Line), "Title") || strings.ContainsAny(ansi.Strip(title.Line), "▀▄█") {
		t.Errorf("expected the title at its normal size, got %q", ansi.Strip(title.Line))
	}
	var part BigHeading
	for i := range page.Lines {
		if h, ok := page.BigHeadingAt(i); ok && h.Text == "Part one" {
			part = h
			break
		}
	}
	if part.Last-part.First != 2 || !strings.Contains(page.Lines[part.First+1], "─") {
		t.Errorf("expected Part one in 3 lines, with its rule beside the middle line, got %+v", part)
	}
	if _, ok := page.BigHeadingAt(title.Last + 1); ok {
		t.Error("expected no big heading below the title")
	}

	// Emoji are left out of the letters, and stay in the words.
	launch, ok := render("# 🚀 Launch ✨\n", TrueColor).BigHeadingAt(0)
	if !ok || launch.Text != "🚀 Launch ✨" {
		t.Errorf("expected big letters with the emoji in the words, got %+v and %t", launch, ok)
	}

	// These headings stay at the normal size: the text goes to a program,
	// the heading is in a quote, it has a letter that big letters do not
	// have, or a word that does not fit.
	for name, tt := range map[string]struct {
		markdown string
		profile  ColorProfile
	}{
		"program": {"# Title\n", NoTTY},
		"quote":   {"> # Title\n", TrueColor},
		"accent":  {"# Café\n", TrueColor},
		"long":    {"# Internationalization\n", TrueColor},
	} {
		page := render(tt.markdown, tt.profile)
		for i := range page.Lines {
			if _, ok := page.BigHeadingAt(i); ok {
				t.Errorf("%s: expected a heading at the normal size", name)
				break
			}
		}
	}

	// The other themes keep the normal size.
	r, err := New(WithThemeName("dracula"), WithColorProfile(TrueColor))
	if err != nil {
		t.Fatal(err)
	}
	if page, _ := r.Render([]byte("# Title\n")); strings.ContainsAny(ansi.Strip(page.String()), "▀▄█") {
		t.Error("expected normal headings in another theme")
	}
}
