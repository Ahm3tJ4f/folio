package tui

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/ahm3tj4f/folio/internal/termsvg"
	"github.com/charmbracelet/x/ansi"
)

// assetsDir is where TestAssets writes the pictures of the README:
//
//	go test ./internal/tui -run TestAssets -assets ../../docs/images
var assetsDir = flag.String("assets", "", "write the pictures of the README to this directory")

// The theme of the pictures, unless a picture shows other themes.
const assetTheme = "flexoki-dark"

// A recorder drives a pager and keeps its screens as frames.
type recorder struct {
	t      *testing.T
	m      model
	w, h   int
	frames []termsvg.Frame
}

// newRecorder returns a recorder of a pager of the size, with the markdown
// open. A nil markdown opens a viewer with no document.
func newRecorder(t *testing.T, markdown []byte, title string, w, h int) *recorder {
	t.Helper()
	m, err := newModel(Config{
		Title:       title,
		Viewer:      "pictures",
		Theme:       assetTheme,
		DarkTheme:   assetTheme,
		LightTheme:  folio.DefaultLightTheme,
		MaxWidth:    74,
		EnableMouse: true,
		Options:     []folio.Option{folio.WithColorProfile(folio.TrueColor)},
	}, markdown, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.wheel = wheelScroll{} // one line for each step of the wheel
	r := &recorder{t: t, m: m, w: w, h: h}
	r.send(tea.WindowSizeMsg{Width: w, Height: h})
	return r
}

// send gives the messages to the pager.
func (r *recorder) send(msgs ...tea.Msg) {
	r.t.Helper()
	r.m = update(r.t, r.m, msgs...)
}

// ask sends a request to the pager, as a program does through its socket.
func (r *recorder) ask(req remote.Request) remote.Response {
	r.t.Helper()
	reply := make(chan remote.Response, 1)
	r.send(remoteMsg{req: req, reply: reply})
	resp := <-reply
	if !resp.OK {
		r.t.Fatalf("the request %s failed: %s", req.Cmd, resp.Error)
	}
	return resp
}

// screen returns the screen of the pager.
func (r *recorder) screen() *termsvg.Screen {
	v := r.m.View()
	return termsvg.Parse(v.Content, r.w, r.h, v.BackgroundColor, v.ForegroundColor)
}

// shot keeps the screen as a frame that shows for the time.
func (r *recorder) shot(d time.Duration, caption string) {
	r.frames = append(r.frames, termsvg.Frame{Screen: r.screen(), Duration: d, Caption: caption})
}

// typeText types the text into the pager, with a frame for each key.
func (r *recorder) typeText(text string, each time.Duration, caption string) {
	for _, c := range text {
		r.send(keys(string(c))...)
		caption += string(c)
		r.shot(each, caption)
	}
}

// color returns a color of the palette of the theme of the pager.
func (r *recorder) color(name string) string {
	return r.m.renderer.Color(folio.Color(name))
}

// write writes the picture to the directory of the assets.
func write(t *testing.T, name string, p termsvg.Picture) {
	t.Helper()
	var b bytes.Buffer
	if err := p.WriteSVG(&b); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(*assetsDir, 0o755); err != nil { //nolint:gosec // a directory of pictures
		t.Fatal(err)
	}
	path := filepath.Join(*assetsDir, name)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil { //nolint:gosec // a picture for the README
		t.Fatal(err)
	}
	t.Logf("%s: %d frames, %d KB", path, len(p.Frames), b.Len()/1024)
}

// asset returns a document of testdata/assets.
func asset(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "assets", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestAssets draws the pictures of the README from the real pager. It runs
// only with -assets.
func TestAssets(t *testing.T) {
	if *assetsDir == "" {
		t.Skip("use -assets DIR to draw the pictures of the README")
	}
	t.Run("themes", assetThemes)
	t.Run("reading", assetReading)
	t.Run("picker", assetPicker)
	t.Run("agents", assetAgents)
	t.Run("gallery", assetGallery)
}

// assetThemes shows one page in one theme after the other.
func assetThemes(t *testing.T) {
	r := newRecorder(t, asset(t, "comet.md"), "README.md", 92, 26)
	r.shot(2200*time.Millisecond, "")
	for _, theme := range []string{
		"catppuccin-mocha", "tokyo-night", "gruvbox-light", "dracula",
		"github-light", "one-dark", "catppuccin-latte", "zedokai",
	} {
		r.ask(remote.Request{Cmd: remote.CmdTheme, Theme: theme})
		r.shot(1600*time.Millisecond, "")
	}
	write(t, "themes.svg", termsvg.Picture{
		Title:  "folio README.md",
		Label:  "folio shows a README in nine of its themes, one after the other",
		Frames: r.frames,
	})
}

// assetReading scrolls with the wheel, searches, and goes to a heading
// with the outline.
func assetReading(t *testing.T) {
	r := newRecorder(t, asset(t, "comet.md"), "README.md", 92, 26)
	r.shot(1400*time.Millisecond, "")
	for range 30 {
		r.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		r.shot(45*time.Millisecond, "scroll")
	}
	r.shot(900*time.Millisecond, "scroll")

	r.send(keys("/")...)
	r.shot(500*time.Millisecond, "/")
	r.typeText("worker", 110*time.Millisecond, "/")
	r.frames[len(r.frames)-1].Duration = 700 * time.Millisecond
	r.send(keys("enter")...)
	r.shot(800*time.Millisecond, "enter")
	for range 2 {
		r.send(keys("n")...)
		r.shot(900*time.Millisecond, "n")
	}

	r.send(keys("o")...)
	r.shot(1000*time.Millisecond, "o")
	for range 3 {
		r.send(keys("down")...)
		r.shot(600*time.Millisecond, "↓")
	}
	r.send(keys("enter")...)
	r.shot(1600*time.Millisecond, "enter")

	r.send(keys("g")...)
	r.shot(1200*time.Millisecond, "g")
	write(t, "reading.svg", termsvg.Picture{
		Title:  "folio README.md",
		Label:  "folio scrolls a README with the mouse wheel, searches it, and goes to a heading from the outline",
		Frames: r.frames,
	})
}

// assetPicker opens the list of themes, tries themes, and filters the list.
func assetPicker(t *testing.T) {
	r := newRecorder(t, asset(t, "comet.md"), "README.md", 92, 26)
	r.shot(1000*time.Millisecond, "")
	r.send(keys("T")...)
	r.shot(1000*time.Millisecond, "T")
	for range 4 {
		r.send(keys("down")...)
		r.shot(800*time.Millisecond, "↓")
	}
	r.typeText("tokyo", 180*time.Millisecond, "")
	r.frames[len(r.frames)-1].Duration = 900 * time.Millisecond
	for range 2 {
		r.send(keys("down")...)
		r.shot(800*time.Millisecond, "↓")
	}
	r.send(keys("enter")...)
	r.shot(1800*time.Millisecond, "enter")
	write(t, "picker.svg", termsvg.Picture{
		Title:  "folio README.md",
		Label:  "The list of themes of folio: the page changes to each theme as you move through the list",
		Frames: r.frames,
	})
}

// A shell is the pane of the agent beside the viewer: lines of a shell.
type shell struct {
	w, h  int
	lines [][]shellRun
}

// A shellRun is a part of a line of the shell in one style.
type shellRun struct {
	text  string
	style termsvg.Style
}

// add adds a line to the shell. A long line wraps.
func (s *shell) add(runs ...shellRun) {
	var line []shellRun
	n := 0
	for _, run := range runs {
		for _, c := range run.text {
			if n == s.w {
				s.lines = append(s.lines, line)
				line, n = nil, 0
			}
			if len(line) > 0 && line[len(line)-1].style == run.style {
				line[len(line)-1].text += string(c)
			} else {
				line = append(line, shellRun{string(c), run.style})
			}
			n++
		}
	}
	s.lines = append(s.lines, line)
}

// screen returns the last lines of the shell.
func (s *shell) screen(paper, ink string) *termsvg.Screen {
	sc := termsvg.Blank(s.w, s.h, paper, ink)
	lines := s.lines
	if len(lines) > s.h {
		lines = lines[len(lines)-s.h:]
	}
	for y, line := range lines {
		x := 0
		for _, run := range line {
			x = sc.Write(x, y, run.text, run.style)
		}
	}
	return sc
}

// assetAgents shows an agent that shows a plan in the viewer, adds to it,
// scrolls the viewer, and reads what the user selected.
func assetAgents(t *testing.T) {
	const left, right, h = 44, 64, 24
	r := newRecorder(t, nil, "", right, h)
	paper, ink := r.color("paper"), r.color("text")
	prompt := termsvg.Style{Fg: r.color("accent"), Bold: true}
	plain := termsvg.Style{Fg: ink}
	muted := termsvg.Style{Fg: r.color("muted")}
	border := termsvg.Style{Fg: r.color("faint")}
	sh := &shell{w: left - 2, h: h}

	var frames []termsvg.Frame
	shot := func(d time.Duration, note string) {
		sc := termsvg.Blank(left+1+right, h, paper, ink)
		sc.Put(1, 0, sh.screen(paper, ink))
		for y := range h {
			sc.Write(left, y, "│", border)
		}
		sc.Put(left+1, 0, r.screen())
		frames = append(frames, termsvg.Frame{Screen: sc, Duration: d, Note: note})
	}
	// command types a command at the prompt, a few characters at a time.
	sh.add(shellRun{"❯ ", prompt})
	command := func(cmd, note string) {
		if n := len(sh.lines); n == 0 || len(sh.lines[n-1]) != 1 || sh.lines[n-1][0].text != "❯ " {
			sh.add(shellRun{"❯ ", prompt})
		}
		at := len(sh.lines) - 1
		for i := 0; i < len(cmd); i += 6 {
			sh.lines = sh.lines[:at]
			sh.add(shellRun{"❯ ", prompt}, shellRun{cmd[:min(i+6, len(cmd))], plain})
			shot(60*time.Millisecond, note)
		}
		sh.lines = sh.lines[:at]
		sh.add(shellRun{"❯ ", prompt}, shellRun{cmd, plain})
	}
	heredoc := func(lines []string, note string) {
		for _, l := range lines {
			sh.add(shellRun{"> ", muted}, shellRun{l, plain})
			shot(90*time.Millisecond, note)
		}
	}

	plan := asset(t, "plan.md")
	shot(1400*time.Millisecond, "")
	note := "the agent shows its plan"
	command("folio show --id plan <<'EOF'", note)
	heredoc([]string{"# Plan: faster search", "", "## Problem", "", "Search takes 2.4 s on a large…", "…", "EOF"}, note)
	r.ask(remote.Request{Cmd: remote.CmdShow, ID: "plan", Markdown: string(plan)})
	sh.add(shellRun{"plan", muted})
	shot(2600*time.Millisecond, note)

	note = "it adds the results, and scrolls to them"
	command("folio show --id plan -a <<'EOF'", note)
	heredoc([]string{"## Results", "", "| Project | Before | After |", "…", "EOF"}, note)
	r.ask(remote.Request{Cmd: remote.CmdShow, ID: "plan", Append: true, Markdown: string(asset(t, "results.md"))})
	sh.add(shellRun{"plan", muted})
	shot(900*time.Millisecond, note)
	command("folio viewer goto results", note)
	r.ask(remote.Request{Cmd: remote.CmdGoto, Section: "results"})
	shot(2200*time.Millisecond, note)

	// The user selects a line of the results with the mouse.
	note = "you select a line"
	row, col := -1, -1
	for i, line := range strings.Split(r.m.viewport.View(), "\n") {
		if c := strings.Index(ansi.Strip(line), "Search is now"); c >= 0 {
			row, col = i, ansi.StringWidth(ansi.Strip(line)[:c])
			break
		}
	}
	if row < 0 {
		t.Fatal("expected the results on the screen")
	}
	end := col + len("Search is now 26 times faster on the large repo.") - 1
	r.send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft})
	shot(400*time.Millisecond, note)
	for x := col + 8; x < end; x += 8 {
		r.send(tea.MouseMotionMsg{X: x, Y: row, Button: tea.MouseLeft})
		shot(70*time.Millisecond, note)
	}
	r.send(tea.MouseMotionMsg{X: end, Y: row, Button: tea.MouseLeft})
	r.send(tea.MouseReleaseMsg{X: end, Y: row, Button: tea.MouseLeft})
	r.send(copiedMsg{text: r.m.selectedText(), message: "copied"})
	shot(1600*time.Millisecond, note)

	note = "the agent reads what you selected"
	command("folio viewer status", note)
	// The lines of "folio viewer status", as it prints them.
	s := r.m.status()
	sh.add(shellRun{"theme", muted}, shellRun{"  " + s.Theme, plain})
	for _, d := range s.Documents {
		sh.add(shellRun{"› ", prompt}, shellRun{d.ID, termsvg.Style{Fg: r.color("strong"), Bold: true}},
			shellRun{"  " + d.Title + "  ", plain}, shellRun{fmt.Sprintf("%d lines", d.Lines), muted})
	}
	v := s.View
	sh.add(shellRun{"view ", muted}, shellRun{fmt.Sprintf("  lines %d to %d, %d%%, in %s", v.FirstLine, v.LastLine, v.Percent, strings.Join(v.Section, " > ")), plain})
	sh.add(shellRun{"selected", muted}, shellRun{"  " + v.Selection, plain})
	sh.add(shellRun{"❯ ", prompt})
	shot(4200*time.Millisecond, note)

	write(t, "agents.svg", termsvg.Picture{
		Title:    "agent  ·  folio viewer",
		Label:    "An agent shows a plan in the folio viewer, adds results to it, and reads the line that the user selected",
		Frames:   frames,
		FontSize: 12,
	})
}

// assetGallery shows a part of a page in nine themes.
func assetGallery(t *testing.T) {
	const doc = "## Comet\n\nA job queue in **one file**. See `Open` and [the docs](https://example.com).\n\n" +
		"```go\n// Send each email three times.\nq.Handle(\"email\", send, Retries(3))\n```\n\n" +
		"- [x] Retries with backoff\n- [ ] Priorities\n"
	themes := []string{
		"flexoki-dark", "catppuccin-mocha", "tokyo-night",
		"gruvbox-dark", "dracula", "one-dark",
		"github-light", "catppuccin-latte", "gruvbox-light",
	}
	const tileW, tileH, gap = 44, 16, 2
	sc := termsvg.Blank(3*tileW+2*gap, 3*(tileH+1)+2*gap-1, "#181818", "#cecdc3")
	for i, id := range themes {
		renderer, err := folio.New(folio.WithThemeName(id), folio.WithWidth(tileW-4), folio.WithColorProfile(folio.TrueColor), folio.WithPaper(false))
		if err != nil {
			t.Fatal(err)
		}
		page, err := renderer.Render([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		paper, ink := renderer.Color("paper"), renderer.Color("text")
		tile := termsvg.Blank(tileW, tileH+1, paper, ink)
		tile.Write(2, 0, id, termsvg.Style{Fg: renderer.Color("muted")})
		lines := page.Lines
		for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
			lines = lines[1:]
		}
		body := termsvg.Parse(strings.Join(lines, "\n"), tileW-4, tileH-1, nil, nil)
		body.Paper, body.Ink = paper, ink
		tile.Put(2, 2, body)
		x, y := (i%3)*(tileW+gap), (i/3)*(tileH+1+gap)
		sc.Put(x, y, tile)
	}
	write(t, "gallery.svg", termsvg.Picture{
		Title:    "folio themes",
		Label:    "Nine of the themes of folio",
		Frames:   []termsvg.Frame{{Screen: sc, Duration: time.Second}},
		FontSize: 11,
	})
}
