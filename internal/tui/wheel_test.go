package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// TestWheelScroll checks the lines of the events of the wheel: one line for
// a notch alone, more lines when the notches come faster, and one line for
// the events of one notch.
func TestWheelScroll(t *testing.T) {
	start := time.Unix(1000, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }

	fixed := wheelScroll{lines: 3, accelerate: true}
	if got := fixed.next(1, at(0)); got != 3 {
		t.Errorf("expected a fixed number of lines, got %d", got)
	}
	local := wheelScroll{}
	if got := local.next(1, at(0)) + local.next(1, at(10)); got != 2 {
		t.Errorf("expected one line for each event in a terminal that speeds up the wheel, got %d", got)
	}

	for _, v := range []struct {
		name   string
		events [][2]int // the time in ms, and the direction
		want   []int
	}{
		{"notches 100 ms apart", [][2]int{{0, 1}, {100, 1}, {200, 1}}, []int{1, 1, 1}},
		{"notches 50 ms apart", [][2]int{{0, 1}, {50, 1}, {100, 1}}, []int{1, 2, 2}},
		{"notches 20 ms apart", [][2]int{{0, 1}, {20, 1}, {40, 1}}, []int{1, 5, 5}},
		{"the part of a line carries", [][2]int{{0, 1}, {40, 1}, {80, 1}}, []int{1, 2, 3}},
		{"a fast spin stops at six lines", [][2]int{{0, 1}, {10, 1}, {20, 1}}, []int{1, 6, 6}},
		{"events of one notch", [][2]int{{0, 1}, {20, 1}, {23, 1}}, []int{1, 5, 1}},
		{"a pause starts again", [][2]int{{0, 1}, {20, 1}, {300, 1}}, []int{1, 5, 1}},
		{"a new direction starts again", [][2]int{{0, 1}, {20, 1}, {40, -1}}, []int{1, 5, 1}},
	} {
		w := wheelScroll{accelerate: true}
		var got []int
		for _, e := range v.events {
			got = append(got, w.next(e[1], at(e[0])))
		}
		if fmt.Sprint(got) != fmt.Sprint(v.want) {
			t.Errorf("%s: expected %v, got %v", v.name, v.want, got)
		}
	}
}

// TestScrollKeys checks how far the keys and the wheel scroll the page.
func TestScrollKeys(t *testing.T) {
	var doc strings.Builder
	for i := range 200 {
		fmt.Fprintf(&doc, "Paragraph %d.\n\n", i)
	}
	m := newTestModel(t, doc.String())
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m.wheel = wheelScroll{}
	height := m.viewport.Height()

	for _, v := range []struct {
		name string
		msgs []tea.Msg
		want int
	}{
		{"line down", keys("j"), 1},
		{"line up", keys("k"), -1},
		{"page down", keys("space"), height - pageOverlap},
		{"page up", keys("b"), -(height - pageOverlap)},
		{"half page down", keys("d"), height / 2},
		{"half page up", keys("u"), -(height / 2)},
		{"wheel down", []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelDown}}, 1},
		{"wheel up", []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelUp}}, -1},
		{"wheel with alt", []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelDown, Mod: tea.ModAlt}}, altWheelFactor},
		{"wheel to the side", []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelRight}}, 0},
	} {
		m.viewport.SetYOffset(50)
		m = update(t, m, v.msgs...)
		if got := m.viewport.YOffset() - 50; got != v.want {
			t.Errorf("%s: expected to scroll %d lines, got %d", v.name, v.want, got)
		}
	}
}
