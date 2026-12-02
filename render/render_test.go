package render

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
)

// TestRender checks the layout of the pages in the testdata directory. Run
// the test with the -update flag to write the golden files again.
func TestRender(t *testing.T) {
	for _, name := range []string{"sample", "elements"} {
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("testdata", name+".md"))
			if err != nil {
				t.Fatal(err)
			}
			page, err := Render(source, Options{Title: name + ".md", Width: 78, Palette: Dark})
			if err != nil {
				t.Fatal(err)
			}
			golden.RequireEqual(t, plain(page))
		})
	}
}

// TestRenderEdges checks that unusual documents fit in the narrowest column.
func TestRenderEdges(t *testing.T) {
	var deep strings.Builder
	for i := range 12 {
		deep.WriteString(strings.Repeat("  ", i) + "- level\n")
	}
	wide := "|" + strings.Repeat(" head |", 12) + "\n" +
		"|" + strings.Repeat(" - |", 12) + "\n" +
		"|" + strings.Repeat(" cell |", 12) + "\n"

	tt := []struct {
		name   string
		source string
		texts  []string // texts that the page shows whole
	}{
		{name: "empty", source: ""},
		{name: "only front matter", source: "---\ntitle: Notes\n---\n"},
		{name: "crlf", source: "# Title\r\n\r\nOne\r\ntwo.\r\n", texts: []string{"Title", "One two."}},
		{name: "deep list", source: deep.String(), texts: []string{"• level"}},
		{name: "many columns", source: wide, texts: []string{"head", "cell"}},
		{name: "wide characters", source: "日本語の文章はとても長くて、折り返しが必要になります。", texts: []string{"日本語"}},
		{name: "empty code block", source: "```go\n```\n", texts: []string{"go"}},
		{name: "deep quote", source: strings.Repeat(">", 12) + " quote\n", texts: []string{"quote"}},
		{name: "code in a deep list", source: deep.String() + strings.Repeat(" ", 24) + "```\n" + strings.Repeat(" ", 24) + "code\n" + strings.Repeat(" ", 24) + "```\n", texts: []string{"code"}},
	}
	for _, v := range tt {
		page, err := Render([]byte(v.source), Options{Width: MinMeasure, Palette: Dark})
		if err != nil {
			t.Errorf("%s: %v", v.name, err)
			continue
		}
		for i, line := range page.Lines {
			if w := ansi.StringWidth(line); w > page.Width {
				t.Errorf("%s: expected line %d to fit in %d cells, got %d: %q", v.name, i, page.Width, w, ansi.Strip(line))
			}
			if strings.ContainsAny(line, "\r\n") {
				t.Errorf("%s: expected line %d to have no line break, got %q", v.name, i, line)
			}
		}
		for _, text := range v.texts {
			if !strings.Contains(plain(page), text) {
				t.Errorf("%s: expected the page to show %q, got:\n%s", v.name, text, plain(page))
			}
		}
		// LineOf searches the source lines, so they must not go down.
		if !slices.IsSorted(page.sources) {
			t.Errorf("%s: expected the source lines to go up, got %v", v.name, page.sources)
		}
	}
}

func TestRenderColors(t *testing.T) {
	page, err := Render([]byte("## Section\n\n- item\n"), Options{Width: 40, Palette: Dark})
	if err != nil {
		t.Fatal(err)
	}

	tt := []struct {
		text string
		sgr  string
	}{
		{text: "Section", sgr: "\x1b[38;2;218;112;44;1m"}, // orange, bold
		{text: "───", sgr: "\x1b[38;2;87;86;83m"},         // faint
		{text: "•", sgr: "\x1b[38;2;218;112;44m"},         // orange
		{text: "item", sgr: "\x1b[38;2;206;205;195m"},     // text
	}
	for _, v := range tt {
		line := find(page, v.text)
		if !strings.Contains(line, v.sgr+v.text) && !strings.Contains(line, v.sgr+"─") {
			t.Errorf("expected %q to be styled %q, got %q", v.text, v.sgr, line)
		}
	}
}

func TestSourceLine(t *testing.T) {
	source := "---\ntitle: Notes\n---\n# Notes\n\nOne.\n\n## Two\n\nThree.\n"
	page, err := Render([]byte(source), Options{Width: 40, Palette: Dark})
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(plain(page), "title") {
		t.Error("expected front matter to be hidden")
	}
	for _, v := range []struct {
		text string
		line int
	}{
		{text: "Notes", line: 4},
		{text: "One.", line: 6},
		{text: "Two", line: 8},
		{text: "Three.", line: 10},
	} {
		i := slices.IndexFunc(page.Lines, func(s string) bool {
			return strings.Contains(ansi.Strip(s), v.text)
		})
		if got := page.SourceLine(i); got != v.line {
			t.Errorf("expected %q to show line %d, got %d", v.text, v.line, got)
		}
		// The blank lines before a block belong to it too.
		if got := page.LineOf(v.line); got > i || page.SourceLine(got) != v.line {
			t.Errorf("expected line %d to start at or before line %d of the page, got %d", v.line, i, got)
		}
	}
}

func TestMeasure(t *testing.T) {
	tt := []struct {
		width, limit, measure int
	}{
		{width: 120, limit: 78, measure: 78},
		{width: 80, limit: 78, measure: 74},
		{width: 10, limit: 78, measure: MinMeasure},
		{width: 120, limit: 60, measure: 60},
	}
	for _, v := range tt {
		if got := Measure(v.width, v.limit); got != v.measure {
			t.Errorf("expected Measure(%d, %d) to be %d, got %d", v.width, v.limit, v.measure, got)
		}
	}
}

func TestMargin(t *testing.T) {
	tt := []struct {
		width, measure, margin int
	}{
		{width: 100, measure: 78, margin: 11},
		{width: 81, measure: 74, margin: 3},
		{width: 10, measure: MinMeasure, margin: 0}, // the column is wider than the screen
	}
	for _, v := range tt {
		if got := Margin(v.width, v.measure); got != v.margin {
			t.Errorf("expected Margin(%d, %d) to be %d, got %d", v.width, v.measure, v.margin, got)
		}
	}
}

func TestFitColumns(t *testing.T) {
	tt := []struct {
		name    string
		natural []int
		words   []int
		width   int
		want    []int
	}{
		{
			name:    "spare space is shared out",
			natural: []int{5, 6, 15},
			words:   []int{5, 6, 5},
			width:   74,
			want:    []int{21, 22, 31},
		},
		{
			name:    "the widest column gives up space",
			natural: []int{67, 10, 63},
			words:   []int{12, 10, 38},
			width:   74,
			want:    []int{26, 10, 38},
		},
		{
			name:    "long words break when they do not fit",
			natural: []int{50, 50},
			words:   []int{50, 50},
			width:   60,
			want:    []int{30, 30},
		},
		{
			name:    "too many columns make the table wider",
			natural: []int{10, 10, 2},
			words:   []int{10, 10, 2},
			width:   6,
			want:    []int{4, 4, 2},
		},
	}
	for _, v := range tt {
		if got := fitColumns(v.natural, v.words, v.width); !slices.Equal(got, v.want) {
			t.Errorf("%s: expected %v, got %v", v.name, v.want, got)
		}
	}
}

func TestExpandTabs(t *testing.T) {
	tt := []struct {
		text   string
		column int
		want   string
	}{
		{text: "\tx", column: 0, want: "    x"},
		{text: "ab\tc", column: 0, want: "ab  c"},
		{text: "\t", column: 2, want: "  "},
		{text: "no tabs", column: 3, want: "no tabs"},
	}
	for _, v := range tt {
		if got := expandTabs(v.text, v.column); got != v.want {
			t.Errorf("expected expandTabs(%q, %d) to be %q, got %q", v.text, v.column, v.want, got)
		}
	}
}

// plain returns the text of the page, without styles.
func plain(page *Page) string {
	var b strings.Builder
	for _, line := range page.Lines {
		b.WriteString(ansi.Strip(line) + "\n")
	}
	return b.String()
}

// find returns the first line of the page that shows the text.
func find(page *Page, text string) string {
	for _, line := range page.Lines {
		if strings.Contains(ansi.Strip(line), text) {
			return line
		}
	}
	return ""
}
