package folio

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
)

var update = flag.Bool("update", false, "write the golden files again")

// golden compares what a test got with the golden file of the name. With
// the -update flag, it writes the file instead.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("unable to read the golden file: %v. Run the test with -update to write it", err)
	}
	if bytes.Equal(got, want) {
		return
	}
	gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := range min(len(gotLines), len(wantLines)) {
		if gotLines[i] != wantLines[i] {
			t.Fatalf("%s: line %d differs\nexpected: %q\n     got: %q", name, i+1, wantLines[i], gotLines[i])
		}
	}
	t.Fatalf("%s: expected %d lines, got %d", name, len(wantLines), len(gotLines))
}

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
				golden(t, doc+"."+v.name+".txt", []byte(page.String()))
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
		for width := 1; width <= 120; width += 7 {
			page, err := Render(source, WithWidth(width), WithColorProfile(TrueColor), WithPaper(true))
			if err != nil {
				t.Fatalf("%s at width %d: %v", doc, width, err)
			}
			// A column that is narrower than a wide letter cannot hold it.
			if width < MinMeasure {
				continue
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
		WithCodeBlock("mermaid", func(_ *Context, block CodeBlock) ([]string, bool) {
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
