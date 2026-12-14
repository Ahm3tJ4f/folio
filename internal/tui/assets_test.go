package tui

import (
	"bytes"
	"encoding/json"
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
		PinHeadings: true,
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
	t.Run("banner", assetBanner)
	t.Run("reading", assetReading)
	t.Run("picker", assetPicker)
	t.Run("agents", assetAgents)
	t.Run("style", assetStyle)
	t.Run("gallery", assetGallery)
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

// A split is a picture of two panes: the shell of an agent on the left,
// and the pager on the right.
type split struct {
	r      *recorder
	sh     *shell
	left   int
	frames []termsvg.Frame

	paper, ink                   string
	prompt, plain, muted, border termsvg.Style
}

// newSplit returns a split with a shell of the width beside the pager of
// the recorder. The shell starts with a prompt.
func newSplit(r *recorder, left int) *split {
	s := &split{
		r: r, sh: &shell{w: left - 2, h: r.h}, left: left,
		paper: r.color("paper"), ink: r.color("text"),
		prompt: termsvg.Style{Fg: r.color("accent"), Bold: true},
		plain:  termsvg.Style{Fg: r.color("text")},
		muted:  termsvg.Style{Fg: r.color("muted")},
		border: termsvg.Style{Fg: r.color("faint")},
	}
	s.sh.add(shellRun{"❯ ", s.prompt})
	return s
}

// shot keeps both panes as a frame that shows for the time, with the note
// below the picture.
func (s *split) shot(d time.Duration, note string) {
	sc := termsvg.Blank(s.left+1+s.r.w, s.r.h, s.paper, s.ink)
	sc.Put(1, 0, s.sh.screen(s.paper, s.ink))
	for y := range s.r.h {
		sc.Write(s.left, y, "│", s.border)
	}
	sc.Put(s.left+1, 0, s.r.screen())
	s.frames = append(s.frames, termsvg.Frame{Screen: sc, Duration: d, Note: note})
}

// command types a command at the prompt, a few characters at a time.
func (s *split) command(cmd, note string) {
	sh := s.sh
	if n := len(sh.lines); n == 0 || len(sh.lines[n-1]) != 1 || sh.lines[n-1][0].text != "❯ " {
		sh.add(shellRun{"❯ ", s.prompt})
	}
	at := len(sh.lines) - 1
	for i := 0; i < len(cmd); i += 6 {
		sh.lines = sh.lines[:at]
		sh.add(shellRun{"❯ ", s.prompt}, shellRun{cmd[:min(i+6, len(cmd))], s.plain})
		s.shot(60*time.Millisecond, note)
	}
	sh.lines = sh.lines[:at]
	sh.add(shellRun{"❯ ", s.prompt}, shellRun{cmd, s.plain})
}

// heredoc types the lines of a here document, one at a time.
func (s *split) heredoc(lines []string, note string) {
	for _, l := range lines {
		s.sh.add(shellRun{"> ", s.muted}, shellRun{l, s.plain})
		s.shot(90*time.Millisecond, note)
	}
}

// assetAgents shows an agent that shows a plan in the viewer, adds to it,
// scrolls the viewer, and reads what the user selected.
func assetAgents(t *testing.T) {
	const left, right, h = 44, 64, 24
	r := newRecorder(t, nil, "", right, h)
	s := newSplit(r, left)
	sh, shot, command, heredoc := s.sh, s.shot, s.command, s.heredoc
	prompt, plain, muted := s.prompt, s.plain, s.muted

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
	st := r.m.status()
	sh.add(shellRun{"theme", muted}, shellRun{"  " + st.Theme, plain})
	for _, d := range st.Documents {
		sh.add(shellRun{"› ", prompt}, shellRun{d.ID, termsvg.Style{Fg: r.color("strong"), Bold: true}},
			shellRun{"  " + d.Title + "  ", plain}, shellRun{fmt.Sprintf("%d lines", d.Lines), muted})
	}
	v := st.View
	sh.add(shellRun{"view ", muted}, shellRun{fmt.Sprintf("  lines %d to %d, %d%%, in %s", v.FirstLine, v.LastLine, v.Percent, strings.Join(v.Section, " > ")), plain})
	sh.add(shellRun{"selected", muted}, shellRun{"  " + v.Selection, plain})
	sh.add(shellRun{"❯ ", prompt})
	shot(4200*time.Millisecond, note)

	write(t, "agents.svg", termsvg.Picture{
		Title:    "agent  ·  folio viewer",
		Label:    "An agent shows a plan in the folio viewer, adds results to it, and reads the line that the user selected",
		Frames:   s.frames,
		FontSize: 12,
	})
}

// say writes what the user asks the agent, in the shell. The words wrap
// below the first word.
func (s *split) say(text, note string) {
	if n := len(s.sh.lines); n > 0 && len(s.sh.lines[n-1]) == 1 && s.sh.lines[n-1][0].text == "❯ " {
		s.sh.lines = s.sh.lines[:n-1] // the empty prompt
	}
	if len(s.sh.lines) > 0 {
		s.sh.add()
	}

	const lead = "you  "
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case len([]rune(lead+line+" "+word)) > s.sh.w:
			lines = append(lines, line)
			line = word
		default:
			line += " " + word
		}
	}
	lines = append(lines, line)

	you := termsvg.Style{Fg: s.r.color("strong"), Bold: true}
	words := termsvg.Style{Fg: s.r.color("text"), Italic: true}
	for i, l := range lines {
		head := lead
		if i > 0 {
			head = strings.Repeat(" ", len(lead))
		}
		s.sh.add(shellRun{head, you}, shellRun{l, words})
	}
	s.sh.add(shellRun{"❯ ", s.prompt})
	s.shot(2200*time.Millisecond, note)
}

// assetStyle shows an agent that changes the look of folio for the user,
// and the viewer that shows each change at once.
func assetStyle(t *testing.T) {
	const left, right, h = 44, 66, 30
	r := newRecorder(t, asset(t, "note.md"), "plan.md", right, h)
	// The pager reads the style as it reads the config file: through its
	// settings, when they change.
	style := map[string]any{}
	r.m.cfg.Reload = func() (Settings, error) { return Settings{Theme: assetTheme}, nil }
	r.m.cfg.LoadTheme = func(name string) (*folio.Theme, error) {
		theme, err := folio.LookupTheme(name)
		if err != nil {
			return nil, err
		}
		patch, err := json.Marshal(style)
		if err != nil {
			return nil, err
		}
		return theme.Patch(patch)
	}
	s := newSplit(r, left)
	set := func(cmd, patch, note string) {
		t.Helper()
		s.command(cmd, note)
		s.shot(500*time.Millisecond, note)
		var p map[string]any
		if err := json.Unmarshal([]byte(patch), &p); err != nil {
			t.Fatal(err)
		}
		for key, value := range p {
			old, _ := style[key].(map[string]any)
			if old == nil {
				old = map[string]any{}
			}
			for k, v := range value.(map[string]any) { //nolint:forcetypeassert // a patch of the test
				old[k] = v
			}
			style[key] = old
		}
		r.send(settingsChangedMsg{})
		s.shot(3200*time.Millisecond, note)
	}

	s.shot(1400*time.Millisecond, "")
	s.say("make the section headings blue and in capitals, and round the tables", "you say what you like")
	set("folio style set h2.color=blue h2.uppercase=true table.border=rounded",
		`{"h2": {"color": "blue", "uppercase": true}, "table": {"border": "rounded"}}`,
		"the agent sets it, and the page follows")

	s.say("set the text like a book: justified, with indented paragraphs", "you say what you like")
	set("folio style set layout.justify=true layout.paragraph_indent=3 layout.paragraph_spacing=0",
		`{"layout": {"justify": true, "paragraph_indent": 3, "paragraph_spacing": 0}}`,
		"the layout is yours too")

	s.say("and real boxes for the tasks, with green marks", "you say what you like")
	set("folio style set list.task_todo=☐ palette.accent=green",
		`{"list": {"task_todo": "☐"}, "palette": {"accent": "green"}}`,
		"your style stays in every theme")

	write(t, "style.svg", termsvg.Picture{
		Title:    "agent  ·  folio viewer",
		Label:    "You tell an agent how you like your documents, and folio shows each change at once",
		Frames:   s.frames,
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

// wordmark is the name of folio in pixels: each row of the picture is a
// row of pixels, and two rows of pixels make a row of cells.
var wordmark = []string{
	"   ######                ##     ##             ",
	"  #######                ##     ##             ",
	"  ##                     ##                    ",
	"  ##                     ##                    ",
	"#######       ######     ##     ##     ######  ",
	"#######      ########    ##     ##    ######## ",
	"  ##        ###    ###   ##     ##   ###    ###",
	"  ##        ##      ##   ##     ##   ##      ##",
	"  ##        ##      ##   ##     ##   ##      ##",
	"  ##        ##      ##   ##     ##   ##      ##",
	"  ##        ##      ##   ##     ##   ##      ##",
	"  ##        ###    ###   ##     ##   ###    ###",
	"  ##         ########    ###    ##    ######## ",
	"  ##          ######      ###   ##     ######  ",
}

// drawWordmark draws the wordmark on the screen at x, y. Its color goes
// from one color to the other, from the left to the right.
func drawWordmark(sc *termsvg.Screen, x, y int, from, to string) {
	width := len(wordmark[0])
	for row := 0; row < len(wordmark); row += 2 {
		for col := range width {
			top, bottom := wordmark[row][col] == '#', row+1 < len(wordmark) && wordmark[row+1][col] == '#'
			glyph := ""
			switch {
			case top && bottom:
				glyph = "█"
			case top:
				glyph = "▀"
			case bottom:
				glyph = "▄"
			default:
				continue
			}
			sc.Write(x+col, y+row/2, glyph, termsvg.Style{Fg: mixHex(from, to, float64(col)/float64(width-1))})
		}
	}
}

// mixHex returns the color between a and b: f is how far it is from a.
func mixHex(a, b string, f float64) string {
	var ar, ag, ab, br, bg, bb int
	if _, err := fmt.Sscanf(a, "#%02x%02x%02x", &ar, &ag, &ab); err != nil {
		return a
	}
	if _, err := fmt.Sscanf(b, "#%02x%02x%02x", &br, &bg, &bb); err != nil {
		return a
	}
	m := func(x, y int) int { return int(float64(x)*(1-f) + float64(y)*f + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", m(ar, br), m(ag, bg), m(ab, bb))
}

// assetBanner draws the banner at the top of the README: the name, and what
// folio is.
func assetBanner(t *testing.T) {
	r, err := folio.New(folio.WithThemeName(assetTheme), folio.WithColorProfile(folio.TrueColor))
	if err != nil {
		t.Fatal(err)
	}
	c := func(name string) string { return r.Color(folio.Color(name)) }
	const w, h = 76, 14
	sc := termsvg.Blank(w, h, c("paper"), c("text"))
	center := func(text string) int { return (w - len([]rune(text))) / 2 }

	drawWordmark(sc, (w-len(wordmark[0]))/2, 1, c("accent"), c("purple"))
	for _, line := range []struct {
		y     int
		text  string
		style termsvg.Style
	}{
		{9, "Markdown, set like a book.", termsvg.Style{Fg: c("strong"), Bold: true}},
		{10, "A reader for people, a writer for agents.", termsvg.Style{Fg: c("muted")}},
		{12, "71 themes · your own style · your own layout", termsvg.Style{Fg: c("faint")}},
	} {
		sc.Write(center(line.text), line.y, line.text, line.style)
	}
	write(t, "banner.svg", termsvg.Picture{
		Label:  "folio: markdown, set like a book. A reader for people, a writer for agents.",
		Frames: []termsvg.Frame{{Screen: sc, Duration: time.Second}},
		Bare:   true,
	})
}
