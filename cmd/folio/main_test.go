package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
)

// TestMain runs folio itself when the test runs its own binary with
// FOLIO_TEST_MAIN set, so that the tests can call folio as a user does.
func TestMain(m *testing.M) {
	if os.Getenv("FOLIO_TEST_FAKE_VIEWER") != "" {
		fakeViewer()
		os.Exit(0)
	}
	if os.Getenv("FOLIO_TEST_MAIN") != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeViewer stands for a viewer that "folio show" opens: it answers the
// first request, and then ends. The last argument is its name.
func fakeViewer() {
	l, err := remote.Listen(os.Args[len(os.Args)-1])
	if err != nil {
		os.Exit(1)
	}
	done := make(chan struct{}, 1)
	go remote.Serve(l, func(req remote.Request) remote.Response {
		done <- struct{}{}
		return remote.Response{OK: true, ID: "launched", Status: &remote.Status{Theme: req.Markdown}}
	})
	select {
	case <-done:
		time.Sleep(200 * time.Millisecond)
	case <-time.After(10 * time.Second):
	}
	_ = l.Close()
}

// testEnv returns the environment of a run of folio: the environment of
// the test, without the terminal multiplexers, which would open real
// panes, and with empty settings.
func testEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	var env []string
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch key {
		case "REX_BLOCK", "TMUX", "ZELLIJ", "ZELLIJ_SESSION_NAME", "WEZTERM_PANE", "KITTY_WINDOW_ID", "FOLIO_LAUNCH", "FOLIO_VIEWER":
			continue
		}
		env = append(env, v)
	}
	env = append(env,
		"FOLIO_TEST_MAIN=1",
		"FOLIO_CONFIG_DIR="+t.TempDir(),
		"XDG_CACHE_HOME="+t.TempDir(),
		"NO_COLOR=1",
		"FOLIO_THEME=", "FOLIO_WIDTH=", "FOLIO_LINKS=",
	)
	return append(env, extra...)
}

// result is what a run of folio wrote, and how it ended.
type result struct {
	stdout, stderr string
	code           int
}

// run runs folio with the arguments and the markdown on stdin, in an empty
// configuration.
func run(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	return runEnv(t, stdin, nil, args...)
}

// runEnv runs folio as run does, with more environment variables.
func runEnv(t *testing.T, stdin string, extra []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...) //nolint:gosec
	cmd.Env = testEnv(t, extra...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{stdout.String(), stderr.String(), code}
}

const doc = `# Guide

Some text with a [link](https://example.com).

## Install

` + "```sh\nbrew install folio\n```" + `

## Usage

Run it.
`

// TestPrint checks the page that folio prints to a pipe: plain text, and
// the markdown with --raw.
func TestPrint(t *testing.T) {
	r := run(t, doc)
	if r.code != 0 || !strings.Contains(r.stdout, "Some text with a link https://example.com.") || strings.Contains(r.stdout, "\x1b") {
		t.Errorf("expected the page as plain text, got %d:\n%s%s", r.code, r.stdout, r.stderr)
	}

	r = run(t, doc, "-s", "install", "--raw", "-")
	if want := "## Install\n\n```sh\nbrew install folio\n```\n\n"; r.stdout != want {
		t.Errorf("expected the markdown of the section %q, got %q", want, r.stdout)
	}

	r = run(t, doc, "-L", "3", "--raw")
	if r.stdout != "Some text with a [link](https://example.com).\n" {
		t.Errorf("expected line 3, got %q", r.stdout)
	}

	r = run(t, doc, "--color", "always", "-p")
	if !strings.Contains(r.stdout, "\x1b[") {
		t.Errorf("expected colors with --color always, got:\n%s", r.stdout)
	}
}

// TestErrors checks that errors go to stderr with a status that tells
// what went wrong.
func TestErrors(t *testing.T) {
	for _, v := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-s", "instal"}, 0, ""},
		{[]string{"-s", "deploy"}, 3, `section not found: "deploy"`},
		{[]string{"-t", "tokio-night", "-p"}, 3, `Did you mean "tokyo-night"?`},
		{[]string{"no-such-file.md"}, 1, "unable to read no-such-file.md"},
		{[]string{"-w", "5"}, 1, "the width must be at least"},
		{[]string{"-L", "9:2"}, 1, "after the last"},
		{[]string{"--links", "sideways"}, 1, "links must be"},
		{[]string{"code", "-i", "9"}, 1, "no code block 9"},
		{[]string{"-s", "s"}, 3, `"s" matches 2 headings`},
		{[]string{"-s", "install", "-L", "11:"}, 1, "not in the section, which has lines 5 to 10"},
	} {
		r := run(t, doc, v.args...)
		if r.code != v.code || !strings.Contains(r.stderr, v.want) {
			t.Errorf("%v: expected status %d and %q, got %d and %q", v.args, v.code, v.want, r.code, r.stderr)
		}
	}
}

// TestInspect checks the commands that describe a document.
func TestInspect(t *testing.T) {
	r := run(t, doc, "outline")
	if r.stdout != "1  Guide\n5    Install\n11    Usage\n" && r.stdout != " 1  Guide\n 5    Install\n11    Usage\n" {
		t.Errorf("expected the outline, got %q", r.stdout)
	}

	var outline []folio.Heading
	r = run(t, doc, "outline", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &outline); err != nil || len(outline) != 3 || outline[1].Slug != "install" {
		t.Errorf("expected the outline as JSON, got %v: %s", err, r.stdout)
	}

	var info folio.Info
	r = run(t, doc, "info", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &info); err != nil || info.Title != "Guide" || len(info.CodeBlocks) != 1 || len(info.Links) != 1 {
		t.Errorf("expected the info as JSON, got %v: %s", err, r.stdout)
	}

	r = run(t, "Just text.\n", "info", "--json")
	if !strings.Contains(r.stdout, `"links": []`) || !strings.Contains(r.stdout, `"outline": []`) {
		t.Errorf("expected empty lists in the JSON, got %s", r.stdout)
	}

	r = run(t, doc, "code", "-i", "1")
	if r.stdout != "brew install folio\n" {
		t.Errorf("expected the code of the block, got %q", r.stdout)
	}

	r = run(t, doc, "links")
	if !strings.Contains(r.stdout, "https://example.com") {
		t.Errorf("expected the links, got %q", r.stdout)
	}

	r = run(t, doc, "grep", "brew")
	if r.code != 0 || !strings.Contains(r.stdout, "Guide > Install") || !strings.Contains(r.stdout, "8  brew install folio") {
		t.Errorf("expected the match under its section, got %d: %q", r.code, r.stdout)
	}
	var matches []grepMatch
	r = run(t, doc, "grep", "--json", "RUN")
	if err := json.Unmarshal([]byte(r.stdout), &matches); err != nil || len(matches) != 0 {
		t.Errorf("expected no match for a pattern with a capital letter, got %v: %s", err, r.stdout)
	}
	r = run(t, doc, "grep", "-i", "--json", "RUN")
	if err := json.Unmarshal([]byte(r.stdout), &matches); err != nil || len(matches) != 1 || matches[0].Slug != "usage" {
		t.Errorf("expected one match in the section Usage, got %v: %s", err, r.stdout)
	}
	r = run(t, doc, "grep", "nothing-like-this")
	if r.code != 1 || r.stdout != "" || r.stderr != "" {
		t.Errorf("expected status 1 and no output when nothing matches, got %d, %q, %q", r.code, r.stdout, r.stderr)
	}

	r = run(t, "", "agents")
	if !strings.Contains(r.stdout, "folio outline") {
		t.Errorf("expected the guide for agents, got %q", r.stdout)
	}
}

// TestThemeCommands checks the commands that list, show, and make themes.
func TestThemeCommands(t *testing.T) {
	r := run(t, "", "themes")
	if !strings.Contains(r.stdout, "flexoki-dark\tdark\tFlexoki Dark") || strings.Count(r.stdout, "\n") < 60 {
		t.Errorf("expected the list of themes, got:\n%s", r.stdout)
	}

	var themes []folio.ThemeInfo
	r = run(t, "", "themes", "--light", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &themes); err != nil || len(themes) == 0 {
		t.Fatalf("expected the light themes as JSON, got %v: %s", err, r.stdout)
	}
	for _, info := range themes {
		if info.Appearance != folio.Light {
			t.Errorf("expected light themes only, got %s", info.ID)
		}
	}

	r = run(t, "", "themes", "show", "gruvbox-dark")
	if _, err := folio.ParseTheme([]byte(r.stdout)); err != nil {
		t.Errorf("expected a theme file, got %v", err)
	}

	r = run(t, "", "themes", "schema")
	if !json.Valid([]byte(r.stdout)) {
		t.Error("expected the schema as JSON")
	}

	r = run(t, "", "themes", "reference")
	if !strings.HasPrefix(r.stdout, "# Theme reference") || !strings.Contains(r.stdout, "`code_block`") {
		t.Errorf("expected the reference as markdown, got:\n%.200s", r.stdout)
	}
}

// TestThemeCheck checks that "folio themes check" finds the problems of
// the themes of the user, and of the style of the config file.
func TestThemeCheck(t *testing.T) {
	dir := t.TempDir()
	env := []string{"FOLIO_CONFIG_DIR=" + dir}
	write := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("themes/good.json", `{"name": "Good", "extends": "dracula", "h2": {"rule": "below"}}`)
	if r := runEnv(t, "", env, "themes", "check"); r.code != 0 || r.stdout != "ok good\n" {
		t.Errorf("expected a good theme, got %d: %s%s", r.code, r.stdout, r.stderr)
	}

	write("themes/bad.json", `{"name": "Bad", "palette": {"acent": "red"}}`)
	write("config.json", `{"style": {"h2": {"color": "orang"}}}`)
	r := runEnv(t, "", env, "themes", "check")
	if r.code != 1 || !strings.Contains(r.stderr, `Did you mean "accent"?`) || !strings.Contains(r.stderr, `"orang" is not a color`) {
		t.Errorf("expected the problems of bad.json and of the style, got %d: %s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "warning") {
		t.Errorf("expected each problem once, got:\n%s", r.stderr)
	}
}

// TestConfigInit checks that a config file with an error does not stop
// the command that writes a new one.
func TestConfigInit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.json")
	if err := os.WriteFile(file, []byte(`{"width": "wide"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "config", "init", "--force") //nolint:gosec
	cmd.Env = append(testEnv(t), "FOLIO_CONFIG_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("expected config init to work, got %v: %s", err, out)
	}
	s := defaultSettings()
	if err := s.readFile(file); err != nil {
		t.Errorf("expected a good config file, got %v", err)
	}
}

// TestThemeSave checks that "folio themes save" saves a good theme from
// stdin or a file, uses it with --use, and saves nothing that is bad.
func TestThemeSave(t *testing.T) {
	dir := t.TempDir()
	env := []string{"FOLIO_CONFIG_DIR=" + dir}
	theme := `{
		// A comment is fine.
		"extends": "tokyo-night",
		"palette": {"accent": "#F2A65A"},
		"layout": {"justify": true},
	}`
	r := runEnv(t, theme, env, "themes", "save", "Harbor Night", "--use")
	file := filepath.Join(dir, "themes", "harbor-night.json")
	if r.code != 0 || strings.TrimSpace(r.stdout) != file {
		t.Fatalf("expected the path of the theme, got %d: %s%s", r.code, r.stdout, r.stderr)
	}
	saved, err := folio.LoadTheme(file)
	if err != nil || saved.Name != "Harbor Night" || saved.Palette.Accent != "#F2A65A" || !saved.Layout.Justify {
		t.Errorf("expected the theme in the file, got %v: %+v", err, saved)
	}
	s := defaultSettings()
	if err := s.readFile(filepath.Join(dir, "config.json")); err != nil || s.Theme != "harbor-night" {
		t.Errorf("expected --use to set the theme, got %q (%v)", s.Theme, err)
	}

	input := filepath.Join(t.TempDir(), "plain.json")
	if err := os.WriteFile(input, []byte(`{"palette": {"accent": "red"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := runEnv(t, "", env, "themes", "save", "Plain", input, "--json"); r.code != 0 || !strings.Contains(r.stdout, `"id": "plain"`) {
		t.Errorf("expected the theme from the file, got %d: %s%s", r.code, r.stdout, r.stderr)
	}

	r = runEnv(t, `{"palette": {"acent": "red"}}`, env, "themes", "save", "Broken")
	if r.code == 0 || !strings.Contains(r.stderr, `Did you mean "accent"?`) {
		t.Errorf("expected an error about the key, got %d: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "themes", "broken.json")); err == nil {
		t.Error("expected a bad theme not to be saved")
	}
}

// TestConfigSet checks that "folio config set" changes one setting, keeps
// the comments of the file, and refuses a bad value.
func TestConfigSet(t *testing.T) {
	dir := t.TempDir()
	env := []string{"FOLIO_CONFIG_DIR=" + dir}
	file := filepath.Join(dir, "config.json")

	for _, args := range [][]string{{"theme", "dracula"}, {"width", "90"}, {"mouse", "false"}} {
		if r := runEnv(t, "", env, append([]string{"config", "set"}, args...)...); r.code != 0 {
			t.Fatalf("config set %v: %s", args, r.stderr)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "// The widest that the text column gets") {
		t.Errorf("expected the comments of the config file, got:\n%s", data)
	}
	s := defaultSettings()
	if err := s.readFile(file); err != nil {
		t.Fatal(err)
	}
	if s.Theme != "dracula" || s.Width != 90 || s.Mouse {
		t.Errorf("expected the new settings, got %+v", s)
	}

	for args, want := range map[[2]string]string{
		{"theme", "dracla"}: `Did you mean "dracula"?`,
		{"widht", "90"}:     `Did you mean "width"?`,
		{"width", "wide"}:   "must be a number",
		{"links", "maybe"}:  "links must be",
	} {
		r := runEnv(t, "", env, "config", "set", args[0], args[1])
		if r.code == 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("config set %v: expected an error with %q, got %d: %s", args, want, r.code, r.stderr)
		}
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(after, data) {
		t.Error("expected a bad value to leave the config file as it was")
	}
}

// TestStyle checks that "folio style" changes the style of the config file
// key by key, refuses a bad style, and removes keys.
func TestStyle(t *testing.T) {
	env := []string{"FOLIO_CONFIG_DIR=" + t.TempDir()}
	style := func(args ...string) map[string]any {
		t.Helper()
		r := runEnv(t, "", env, append([]string{"style"}, args...)...)
		if r.code != 0 {
			t.Fatalf("style %v: %s", args, r.stderr)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
			t.Fatalf("style %v: expected JSON, got %v: %s", args, err, r.stdout)
		}
		return got
	}
	if got := style(); len(got) != 0 {
		t.Errorf("expected no style at first, got %v", got)
	}
	style("set", "h2.color=orange", "h2.rule=below", `list.bullets=["•","◦"]`, "code_block.line_numbers=true")
	got := style("set", `{"h2": {"uppercase": true}, "table": {"border": "rounded"}}`)
	want := map[string]any{
		"h2":         map[string]any{"color": "orange", "rule": "below", "uppercase": true},
		"list":       map[string]any{"bullets": []any{"•", "◦"}},
		"code_block": map[string]any{"line_numbers": true},
		"table":      map[string]any{"border": "rounded"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected the style %v, got %v", want, got)
	}

	for _, args := range [][]string{{"h2.colr=red"}, {"h2.color=orang"}, {"table.border=thick"}, {"h2"}} {
		if r := runEnv(t, "", env, append([]string{"style", "set"}, args...)...); r.code == 0 {
			t.Errorf("style set %v: expected an error", args)
		}
	}
	if got := style(); !reflect.DeepEqual(got, want) {
		t.Errorf("expected a bad style to change nothing, got %v", got)
	}

	got = style("reset", "h2.rule", "list", "code_block", "table")
	if want := map[string]any{"h2": map[string]any{"color": "orange", "uppercase": true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("expected the style %v, got %v", want, got)
	}
	if r := runEnv(t, "", env, "style", "reset"); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if got := style(); len(got) != 0 {
		t.Errorf("expected no style after a reset, got %v", got)
	}
}

// TestParseLines checks the ranges of lines that --lines takes.
func TestParseLines(t *testing.T) {
	for s, want := range map[string][2]int{
		"10":    {10, 10},
		"10:20": {10, 20},
		"10-20": {10, 20},
		"10:":   {10, 0},
		":20":   {1, 20},
	} {
		from, to, err := parseLines(s)
		if err != nil || from != want[0] || to != want[1] {
			t.Errorf("%q: expected %v, got %d, %d, %v", s, want, from, to, err)
		}
	}
	for _, s := range []string{"", "a", "0", "5:2", "1:b"} {
		if _, _, err := parseLines(s); err == nil {
			t.Errorf("%q: expected an error", s)
		}
	}
}

// TestSettings checks the order in which the settings come: the config
// file, then the environment.
func TestSettings(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.json")
	if err := os.WriteFile(file, []byte(`{
		// A comment.
		"theme": "light",
		"light_theme": "one-light",
		"width": 60,
		"style": {"h1": {"color": "red"}},
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	s := defaultSettings()
	if err := s.readFile(file); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"FOLIO_WIDTH": "70"}
	if err := s.readEnv(func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	if s.Width != 70 || s.themeName(nil) != "one-light" {
		t.Errorf("expected width 70 and one-light, got %d and %q", s.Width, s.themeName(nil))
	}
	theme, err := s.loadTheme(s.themeName(nil))
	if err != nil || theme.H1.Color != "red" {
		t.Errorf("expected the style of the config file on the theme, got %v", err)
	}
	if got := s.themeName(func() string { return themeDark }); got != "one-light" {
		t.Errorf("expected the theme of the file to win over the system, got %q", got)
	}
	s.Theme = themeAuto
	if got := s.themeName(func() string { return themeDark }); got != folio.DefaultDarkTheme {
		t.Errorf("expected auto to follow the system, got %q", got)
	}

	if err := os.WriteFile(file, []byte(`{"widht": 60}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.readFile(file); err == nil || !strings.Contains(err.Error(), `Did you mean "width"?`) {
		t.Errorf("expected a hint for a key with a typing error, got %v", err)
	}
	if err := s.readEnv(func(string) string { return "wide" }); err == nil {
		t.Error("expected an error for a width that is not a number")
	}
}

// TestShow checks that "folio show" sends the document to the viewer, and
// that the viewer commands send their requests.
func TestShow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOLIO_RUNTIME_DIR", dir)
	env := []string{"FOLIO_RUNTIME_DIR=" + dir, "FOLIO_VIEWER=test"}

	r := runEnv(t, "# Plan\n", env, "show", "--no-launch")
	if r.code != 1 || !strings.Contains(r.stderr, `no viewer is open: "test"`) {
		t.Errorf("expected an error without a viewer, got %d: %q", r.code, r.stderr)
	}

	l, err := remote.Listen("test")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close() //nolint:errcheck
	requests := make(chan remote.Request, 10)
	go remote.Serve(l, func(req remote.Request) remote.Response {
		requests <- req
		return remote.Response{OK: true, ID: "plan", Status: &remote.Status{Theme: "one-dark", Documents: []remote.Document{}}}
	})

	r = runEnv(t, "# Plan\n\nStep one.\n", env, "show", "-s", "risks", "--id", "plan")
	if r.code != 0 || r.stdout != "plan\n" {
		t.Fatalf("expected the ID of the document, got %d: %q %q", r.code, r.stdout, r.stderr)
	}
	if req := <-requests; req.Cmd != remote.CmdShow || req.Markdown != "# Plan\n\nStep one.\n" || req.Section != "risks" || req.ID != "plan" {
		t.Errorf("expected the document to reach the viewer, got %+v", req)
	}

	r = runEnv(t, "", env, "show", "--markdown", "- one more", "--append", "--id", "plan")
	if req := <-requests; r.code != 0 || !req.Append || req.Markdown != "- one more" {
		t.Errorf("expected markdown that is added, got %+v", req)
	}

	r = runEnv(t, "", env, "viewer", "goto", "42")
	if req := <-requests; r.code != 0 || req.Cmd != remote.CmdGoto || req.Line != 42 {
		t.Errorf("expected a goto to line 42, got %+v", req)
	}

	r = runEnv(t, "", env, "viewer", "status", "--json")
	var resp remote.Response
	if err := json.Unmarshal([]byte(r.stdout), &resp); err != nil || resp.Status.Theme != "one-dark" {
		t.Errorf("expected the status as JSON, got %v: %q", err, r.stdout)
	}
	<-requests
}

// TestShowLaunch checks that "folio show" opens a viewer with the command
// of FOLIO_LAUNCH when no viewer is open.
func TestShowLaunch(t *testing.T) {
	dir := t.TempDir()
	env := []string{
		"FOLIO_RUNTIME_DIR=" + dir, "FOLIO_VIEWER=launched",
		"FOLIO_LAUNCH=FOLIO_TEST_FAKE_VIEWER=1 {} &",
	}
	r := runEnv(t, "", env, "show", "--markdown", "# Hello", "--json")
	var resp remote.Response
	if err := json.Unmarshal([]byte(r.stdout), &resp); err != nil || resp.ID != "launched" || resp.Status.Theme != "# Hello" {
		t.Errorf("expected the opened viewer to answer, got %v: %q %q", err, r.stdout, r.stderr)
	}
}

// TestMCP checks the server of the Model Context Protocol: the handshake,
// the list of tools, and a call that reaches the viewer.
func TestMCP(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOLIO_RUNTIME_DIR", dir)
	l, err := remote.Listen("mcp")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close() //nolint:errcheck
	go remote.Serve(l, func(req remote.Request) remote.Response {
		return remote.Response{OK: true, ID: req.ID, Status: &remote.Status{Theme: "dracula"}}
	})

	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"show_document","arguments":{"markdown":"# Hi","id":"hi"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"set_theme","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"nothing"}`,
	}, "\n") + "\n"
	r := runEnv(t, in, []string{"FOLIO_RUNTIME_DIR=" + dir, "FOLIO_VIEWER=mcp"}, "mcp")

	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 answers, got %d: %s %s", len(lines), r.stdout, r.stderr)
	}
	for _, v := range []struct {
		line int
		want string
	}{
		{0, `"protocolVersion":"2025-03-26"`},
		{1, `"name":"show_document"`},
		{2, `\"theme\": \"dracula\"`},
		{3, `"isError":false`},
		{4, `"code":-32601`},
	} {
		if !strings.Contains(lines[v.line], v.want) {
			t.Errorf("answer %d: expected %s, got %s", v.line+1, v.want, lines[v.line])
		}
	}
}

// TestMCPStyle checks the tools of the MCP server that change how folio
// looks: the style, the reference of its keys, and themes of the user.
func TestMCPStyle(t *testing.T) {
	cfgDir := t.TempDir()
	call := func(id int, name, args string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, args)
	}
	in := strings.Join([]string{
		call(1, "set_style", `{"style": {"h2": {"color": "orange", "rule": "below"}, "list": {"bullets": ["▸"]}}}`),
		call(2, "set_style", `{"style": {"h2": {"colr": "red"}}}`),
		call(3, "reset_style", `{"keys": ["h2.rule"]}`),
		call(4, "get_style", `{}`),
		call(5, "style_reference", `{}`),
		call(6, "save_theme", `{"name": "Harbor", "theme": {"extends": "tokyo-night", "palette": {"accent": "#F2A65A"}}, "use": true}`),
		call(7, "save_theme", `{"name": "Broken", "theme": {"palette": {"acent": "red"}}}`),
		call(8, "list_themes", `{}`),
		call(9, "get_style", `{}`),
	}, "\n") + "\n"
	r := runEnv(t, in, []string{"FOLIO_CONFIG_DIR=" + cfgDir, "FOLIO_VIEWER=none"}, "mcp")

	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 9 {
		t.Fatalf("expected 9 answers, got %d: %s %s", len(lines), r.stdout, r.stderr)
	}
	for i, want := range []string{
		`\"rule\": \"below\"`,
		`Did you mean \"color\"?`,
		`\"color\": \"orange\"`,
		`\"dark_theme\": \"flexoki-dark\"`,
		"# Theme reference",
		`\"id\": \"harbor\"`,
		`Did you mean \"accent\"?`,
		"harbor (dark): Harbor",
		`\"theme\": \"harbor\"`,
	} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("answer %d: expected %s, got %.300s", i+1, want, lines[i])
		}
	}
	for _, i := range []int{1, 6} {
		if !strings.Contains(lines[i], `"isError":true`) {
			t.Errorf("answer %d: expected an error, got %.200s", i+1, lines[i])
		}
	}
	if strings.Contains(lines[2], "below") {
		t.Errorf("expected reset_style to remove h2.rule, got %s", lines[2])
	}

	s := defaultSettings()
	if err := s.readFile(filepath.Join(cfgDir, "config.json")); err != nil {
		t.Fatal(err)
	}
	if s.Theme != "harbor" {
		t.Errorf("expected save_theme to set the theme, got %q", s.Theme)
	}
	if _, err := folio.LoadTheme(filepath.Join(cfgDir, "themes", "harbor.json")); err != nil {
		t.Errorf("expected a good theme file, got %v", err)
	}
}

// TestViewerEnv checks that a viewer that folio opens in a new pane gets
// the settings of folio in the environment, and nothing else.
func TestViewerEnv(t *testing.T) {
	got := viewerEnv([]string{
		"HOME=/home/me", "FOLIO_CONFIG_DIR=/tmp/my cfg", "FOLIO_VIEWER=x", "FOLIO_LAUNCH=y",
		"FOLIO_TEST_MAIN=1", "XDG_RUNTIME_DIR=/run/user/1", "FOLIO_THEME=dracula",
	})
	want := []string{"env", "FOLIO_CONFIG_DIR=/tmp/my cfg", "FOLIO_THEME=dracula", "XDG_RUNTIME_DIR=/run/user/1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %q, got %q", want, got)
	}
	if got := viewerEnv([]string{"HOME=/home/me"}); got != nil {
		t.Errorf("expected no env command without settings, got %q", got)
	}

	t.Setenv("REX_BLOCK", "")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("FOLIO_LAUNCH", "")
	t.Setenv("FOLIO_CONFIG_DIR", "/tmp/cfg")
	cmd, err := launchCommand("/bin/folio", "notes")
	if err != nil {
		t.Fatal(err)
	}
	if line := strings.Join(cmd, " "); !strings.Contains(line, "env FOLIO_CONFIG_DIR=/tmp/cfg") || !strings.HasSuffix(line, "/bin/folio viewer --viewer notes") {
		t.Errorf("expected the viewer to get the config directory, got %q", line)
	}
}

// TestVersion checks the version that a binary reports: a release, a
// build of a commit, and a build with changes that are not committed.
func TestVersion(t *testing.T) {
	vcs := func(revision, time, modified string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: revision}, {Key: "vcs.time", Value: time}, {Key: "vcs.modified", Value: modified}}
	}
	for _, v := range []struct {
		main     string
		settings []debug.BuildSetting
		want     string
	}{
		{"v1.2.3", nil, "1.2.3"},
		{"v0.0.0-20261213122108-d963597926f6", vcs("d963597926f62d3c", "2026-12-13T12:21:08Z", "false"), "dev-d963597 (2026-12-13)"},
		{"v0.0.0-20261213122108-d963597926f6+dirty", vcs("d963597926f62d3c", "2026-12-13T12:21:08Z", "true"), "dev-d963597-dirty (2026-12-13)"},
		{"v0.0.0-20261213122108-d963597926f6", nil, "dev-d963597 (2026-12-13)"},
		{"(devel)", nil, "dev"},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: v.main}, Settings: v.settings}
		if got := versionOf(info); got != v.want {
			t.Errorf("%s: expected %q, got %q", v.main, v.want, got)
		}
	}
}
