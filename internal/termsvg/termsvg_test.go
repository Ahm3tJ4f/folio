package termsvg

import (
	"image/color"
	"strings"
	"testing"
	"time"
)

// TestParse checks that the cells of a screen get the text and the styles
// of the escape sequences.
func TestParse(t *testing.T) {
	paper, ink := color.RGBA{0x10, 0x10, 0x10, 0xff}, color.RGBA{0xee, 0xee, 0xee, 0xff}
	s := Parse("\x1b[1;38;2;255;0;0mhi\x1b[0m \x1b[7mx\x1b[0m\n日", 6, 2, paper, ink)
	if c := s.Cells[0][0]; c.Text != "h" || !c.Style.Bold || c.Style.Fg != "#ff0000" {
		t.Errorf("expected a bold red h, got %+v", c)
	}
	if c := s.Cells[0][3]; c.Style.Fg != "#101010" || c.Style.Bg != "#eeeeee" {
		t.Errorf("expected reverse video to swap the paper and the ink, got %+v", c)
	}
	if a, b := s.Cells[1][0], s.Cells[1][1]; a.Text != "日" || a.Width != 2 || b.Width != 0 {
		t.Errorf("expected a wide character in two cells, got %+v %+v", a, b)
	}
}

// TestWriteSVG checks that frames that look the same become one, and that
// the frames of an animation take turns.
func TestWriteSVG(t *testing.T) {
	one := Blank(10, 2, "#000000", "#ffffff")
	one.Write(0, 0, "hello", Style{Bold: true})
	two := one.Clone()
	two.Write(0, 1, "world", Style{Bg: "#333333"})

	var b strings.Builder
	p := Picture{Title: "test", Frames: []Frame{
		{Screen: one, Duration: time.Second},
		{Screen: one.Clone(), Duration: time.Second},
		{Screen: two, Duration: 2 * time.Second, Caption: "j"},
	}}
	if err := p.WriteSVG(&b); err != nil {
		t.Fatal(err)
	}
	svg := b.String()
	for _, want := range []string{
		`<g class="f0">`, `<g class="f1">`, "animation:k1 4000ms",
		"@keyframes k1{0%{opacity:0}50%{opacity:1}}", `textLength="39"`,
		">hello</text>", `fill="#333333"`, ">j</text>",
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("expected %q in the picture", want)
		}
	}
	if strings.Contains(svg, `class="f2"`) {
		t.Error("expected two frames that look the same to become one")
	}
}

// TestBlocks checks that block elements are shapes, that boxes are drawn,
// and that a bare picture has no title bar.
func TestBlocks(t *testing.T) {
	s := Blank(4, 1, "#000000", "#ffffff")
	s.Write(0, 0, "██▀", Style{Fg: "#ff0000"})
	s.Boxes = []Box{{X: 0, Y: 0, W: 4, H: 1, Stroke: "#333333"}}
	var b strings.Builder
	if err := (Picture{Title: "blocks", Bare: true, Frames: []Frame{{Screen: s, Duration: time.Second}}}).WriteSVG(&b); err != nil {
		t.Fatal(err)
	}
	svg := b.String()
	for _, want := range []string{`width="15.6" height="18" fill="#ff0000"`, `height="9" fill="#ff0000"`, `stroke="#333333"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("expected %q in the picture", want)
		}
	}
	if strings.Contains(svg, "█") || strings.Contains(svg, "<circle") {
		t.Error("expected no block glyphs and no title bar")
	}
}
