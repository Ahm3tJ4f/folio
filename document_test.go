package folio

import (
	"errors"
	"strings"
	"testing"
)

const guide = `---
title: Guide
---

# Guide

Intro text with a [link](https://example.com "Example") and ![a logo](logo.png).

## Install

Some words here.

### macOS

` + "```sh\nbrew install folio\n```" + `

### Linux

Use <https://example.org>.

## Usage

` + "```go\nfmt.Println(1)\n```" + `

## Usage notes

Last words.
`

// TestDocumentOutline checks the headings that a document lists, with the
// lines of their sections and their paths.
func TestDocumentOutline(t *testing.T) {
	doc := Parse([]byte(guide))
	want := []Heading{
		{Level: 1, Text: "Guide", Slug: "guide", Line: 5, EndLine: 31, Path: []string{"Guide"}},
		{Level: 2, Text: "Install", Slug: "install", Line: 9, EndLine: 22, Path: []string{"Guide", "Install"}},
		{Level: 3, Text: "macOS", Slug: "macos", Line: 13, EndLine: 18, Path: []string{"Guide", "Install", "macOS"}},
		{Level: 3, Text: "Linux", Slug: "linux", Line: 19, EndLine: 22, Path: []string{"Guide", "Install", "Linux"}},
		{Level: 2, Text: "Usage", Slug: "usage", Line: 23, EndLine: 28, Path: []string{"Guide", "Usage"}},
		{Level: 2, Text: "Usage notes", Slug: "usage-notes", Line: 29, EndLine: 31, Path: []string{"Guide", "Usage notes"}},
	}
	got := doc.Outline()
	if len(got) != len(want) {
		t.Fatalf("expected %d headings, got %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Level != w.Level || g.Text != w.Text || g.Slug != w.Slug || g.Line != w.Line ||
			g.EndLine != w.EndLine || strings.Join(g.Path, ">") != strings.Join(w.Path, ">") {
			t.Errorf("heading %d: expected %+v, got %+v", i, w, g)
		}
	}
	if doc.Title() != "Guide" || !strings.Contains(doc.FrontMatter(), "title: Guide") {
		t.Errorf("expected the title and the front matter, got %q and %q", doc.Title(), doc.FrontMatter())
	}
}

// TestDocumentSection checks the queries that select a section, and the
// errors when a query selects none or more than one.
func TestDocumentSection(t *testing.T) {
	doc := Parse([]byte(guide))
	for query, line := range map[string]int{
		"install":           9,
		"#install":          9,
		"INSTALL":           9,
		"Install > macOS":   13,
		"guide>install>mac": 13,
		"linux":             19,
		"usage":             23,
		"usage notes":       29,
		"notes":             29,
	} {
		h, err := doc.FindHeading(query)
		if err != nil {
			t.Errorf("%q: %v", query, err)
			continue
		}
		if h.Line != line {
			t.Errorf("%q: expected the heading on line %d, got line %d", query, line, h.Line)
		}
	}

	section, err := doc.Section("install")
	if err != nil {
		t.Fatal(err)
	}
	if section.FirstLine() != 9 || section.LastLine() != 22 {
		t.Errorf("expected lines 9 to 22, got %d to %d", section.FirstLine(), section.LastLine())
	}
	source := string(section.Source())
	if !strings.HasPrefix(source, "## Install") || !strings.Contains(source, "Use <https://example.org>.") || strings.Contains(source, "Usage") {
		t.Errorf("expected the markdown of the section, got:\n%s", source)
	}
	if got := len(section.CodeBlocks()); got != 1 {
		t.Errorf("expected 1 code block in the section, got %d", got)
	}
	if got := len(section.Outline()); got != 3 {
		t.Errorf("expected 3 headings in the section, got %d", got)
	}

	_, err = doc.Section("deploy")
	if !errors.Is(err, ErrSectionNotFound) {
		t.Errorf("expected ErrSectionNotFound, got %v", err)
	}
	_, err = doc.Section("s")
	if !errors.Is(err, ErrAmbiguousSection) || !strings.Contains(err.Error(), "Guide > Install") {
		t.Errorf("expected an error that lists the headings, got %v", err)
	}
	_, err = doc.Section("instll")
	if err == nil || !strings.Contains(err.Error(), `Did you mean "Install"?`) {
		t.Errorf("expected a hint, got %v", err)
	}
}

// TestDocumentParts checks the links, the code blocks, the stats, and
// the parts of lines.
func TestDocumentParts(t *testing.T) {
	doc := Parse([]byte(guide))

	links := doc.Links()
	want := []Link{
		{Kind: "link", Text: "link", URL: "https://example.com", Title: "Example", Line: 7},
		{Kind: "image", Text: "a logo", URL: "logo.png", Line: 7},
		{Kind: "autolink", Text: "https://example.org", URL: "https://example.org", Line: 21},
	}
	if len(links) != len(want) {
		t.Fatalf("expected %d links, got %+v", len(want), links)
	}
	for i := range want {
		if links[i] != want[i] {
			t.Errorf("link %d: expected %+v, got %+v", i, want[i], links[i])
		}
	}

	blocks := doc.CodeBlocks()
	if len(blocks) != 2 {
		t.Fatalf("expected 2 code blocks, got %d", len(blocks))
	}
	if b := blocks[0]; b.Language != "sh" || b.Code != "brew install folio\n" || b.Line != 15 || b.EndLine != 17 {
		t.Errorf("expected the sh block on lines 15 to 17, got %+v", b)
	}

	stats := doc.Stats()
	if stats.Lines != 31 || stats.Words == 0 || stats.ReadingMinutes != 1 {
		t.Errorf("expected 31 lines and a minute of reading, got %+v", stats)
	}

	part := doc.Lines(23, 28)
	if got := len(part.Outline()); got != 1 {
		t.Errorf("expected 1 heading in lines 23 to 28, got %d", got)
	}
	if h, ok := doc.HeadingAt(16); !ok || h.Text != "macOS" {
		t.Errorf("expected line 16 to be under macOS, got %+v", h)
	}
	if out := doc.Lines(-5, 1000); out.FirstLine() != 1 || out.LastLine() != 31 {
		t.Errorf("expected lines out of range to move into range, got %d to %d", out.FirstLine(), out.LastLine())
	}
}

// TestSlugify checks the slugs of headings, which are those of GitHub.
func TestSlugify(t *testing.T) {
	doc := Parse([]byte("# Hello, World!\n# Hello, World!\n# `code` and *stars*\n# Ünïcödé Title\n# C++ & Go\n"))
	want := []string{"hello-world", "hello-world-1", "code-and-stars", "ünïcödé-title", "c--go"}
	for i, h := range doc.Outline() {
		if h.Slug != want[i] {
			t.Errorf("%q: expected the slug %q, got %q", h.Text, want[i], h.Slug)
		}
	}
}

// BenchmarkParse measures how long it takes to parse a document and to
// read its structure.
func BenchmarkParse(b *testing.B) {
	source := []byte(strings.Repeat(guide, 50))
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	for b.Loop() {
		_ = Parse(source).Info()
	}
}

// TestFrontMatter checks what counts as front matter: data between lines
// of "---" or "+++" at the start, but not text between two thematic
// breaks.
func TestFrontMatter(t *testing.T) {
	for _, v := range []struct {
		source, front, title string
		lines                int
	}{
		{"---\ntitle: A\n---\n# B\n", "title: A\n", "A", 4},
		{"---\n# a comment\nauthor: x\n---\ntext\n", "# a comment\nauthor: x\n", "", 5},
		{"+++\ntitle = \"T\"\n+++\ntext\n", "title = \"T\"\n", "T", 4},
		{"---\n---\ntext\n", "", "", 3},
		{"---\n\nslide one\n\n---\n\nslide two\n", "", "", 7},
		{"---\ntitle:\nauthor: x\n---\n", "title:\nauthor: x\n", "", 4},
	} {
		doc := Parse([]byte(v.source))
		if doc.FrontMatter() != v.front || doc.Title() != v.title || doc.Stats().Lines != v.lines {
			t.Errorf("%q: expected front matter %q, title %q, and %d lines, got %q, %q, and %d",
				v.source, v.front, v.title, v.lines, doc.FrontMatter(), doc.Title(), doc.Stats().Lines)
		}
	}

	out, err := RenderString("---\n\nslide one\n\n---\n\nslide two\n", WithColorProfile(NoTTY))
	if err != nil || !strings.Contains(out, "slide one") {
		t.Errorf("expected the text between the breaks on the page, got %q", out)
	}
}
