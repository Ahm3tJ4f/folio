package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ahm3tj4f/folio"
)

// TestMain runs folio itself when the test runs its own binary with
// FOLIO_TEST_MAIN set, so that the tests can call folio as a user does.
func TestMain(m *testing.M) {
	if os.Getenv("FOLIO_TEST_MAIN") != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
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
	cmd := exec.Command(os.Args[0], args...) //nolint:gosec
	cmd.Env = append(os.Environ(),
		"FOLIO_TEST_MAIN=1",
		"FOLIO_CONFIG_DIR="+t.TempDir(),
		"XDG_CACHE_HOME="+t.TempDir(),
		"NO_COLOR=1",
		"FOLIO_THEME=", "FOLIO_WIDTH=", "FOLIO_LINKS=",
	)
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

	dir := t.TempDir()
	r = run(t, "", "themes", "import", "-o", dir, filepath.Join("..", "..", "testdata", "zed.json"))
	if r.code != 0 {
		t.Fatalf("expected the import to work, got %s", r.stderr)
	}
	if _, err := folio.LoadTheme(filepath.Join(dir, "test-dark.json")); err != nil {
		t.Error(err)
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
	cmd.Env = append(os.Environ(), "FOLIO_TEST_MAIN=1", "FOLIO_CONFIG_DIR="+dir, "XDG_CACHE_HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("expected config init to work, got %v: %s", err, out)
	}
	s := defaultSettings()
	if err := s.readFile(file); err != nil {
		t.Errorf("expected a good config file, got %v", err)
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
