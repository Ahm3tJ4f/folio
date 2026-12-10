package folio

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/ahm3tj4f/folio/internal/suggest"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	astext "github.com/yuin/goldmark/extension/ast"
	gmtext "github.com/yuin/goldmark/text"
)

// The errors of [Document.Section] and [Document.FindHeading]. Use
// errors.Is to test for them.
var (
	// ErrSectionNotFound is the error when no heading of a document
	// matches the query.
	ErrSectionNotFound = errors.New("section not found")
	// ErrAmbiguousSection is the error when more than one heading of a
	// document matches the query. The error lists the headings, so a
	// path of headings can select one of them.
	ErrAmbiguousSection = errors.New("section is ambiguous")
)

// frontMatter matches front matter at the start of a document: YAML between
// lines of "---", or TOML between lines of "+++".
var frontMatter = regexp.MustCompile(`(?s)\A(?:---\r?\n(.*?\r?\n)?---|\+\+\+\r?\n(.*?\r?\n)?\+\+\+)[ \t]*(?:\r?\n|\z)`)

// frontMatterTitle matches the title in YAML or TOML front matter.
var frontMatterTitle = regexp.MustCompile(`(?m)^title[ \t]*[:=][ \t]*(.+?)[ \t]*$`)

// frontMatterKey matches the first line of front matter that has data: a
// key of YAML or TOML, or a table of TOML. A document that starts with a
// thematic break has text there, and no front matter.
var frontMatterKey = regexp.MustCompile(`^(?:[\w"'.-][^:=\n]*[:=]|\[[^\]\n]+\])`)

// findFrontMatter returns the front matter at the start of the source,
// without the lines that mark it, and where it ends. It returns -1 if the
// source has no front matter.
func findFrontMatter(source []byte) (data string, end int) {
	m := frontMatter.FindSubmatchIndex(source)
	if m == nil {
		return "", -1
	}
	for _, group := range [][2]int{{m[2], m[3]}, {m[4], m[5]}} {
		if group[0] >= 0 {
			data = string(source[group[0]:group[1]])
		}
	}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !frontMatterKey.MatchString(line) {
			return "", -1
		}
		break
	}
	return data, m[1]
}

// A Document is a markdown document that was parsed. It gives the structure
// of the document: its outline, its links, and its code blocks. A
// [Renderer] sets it as a [Page].
//
// A Document can be a part of a document: [Document.Section] and
// [Document.Lines] return such parts. A part knows the whole document, so
// the line numbers in a part are the line numbers in the whole document.
//
// A Document does not change after [Parse] returns it, and it is safe for
// use by more than one goroutine.
type Document struct {
	source  []byte   // the whole source
	body    []byte   // the source without the front matter
	skipped int      // the lines of front matter before the body
	breaks  []int    // the offsets of the line breaks in the body
	root    ast.Node // the document node
	lines   int      // the number of lines of the source

	// from and to are the first and the last line of the part of the
	// document, counting from 1. A whole document goes from 1 to lines.
	from, to int

	shared *shared
}

// shared holds what all parts of a document have in common, and what is
// found one time only.
type shared struct {
	outlineOnce sync.Once
	outline     []Heading

	codeMu sync.Mutex
	code   map[ast.Node]*codeTokens // the tokens of code blocks
}

// A Heading is a heading of a document.
type Heading struct {
	// Level is the level of the heading, from 1 to 6.
	Level int `json:"level"`
	// Text is the text of the heading, without styles.
	Text string `json:"text"`
	// Slug is the name of the heading in links, such as "getting-started".
	// It is made in the way of GitHub.
	Slug string `json:"slug"`
	// Line is the line of the source that the heading is on, counting
	// from 1.
	Line int `json:"line"`
	// EndLine is the last line of the section that the heading opens: the
	// line before the next heading of the same level or of a higher one.
	EndLine int `json:"end_line"`
	// Path holds the texts of the headings that the heading is below, from
	// the top down, and then its own text.
	Path []string `json:"path"`
}

// A Link is a link or an image of a document.
type Link struct {
	// Kind is "link", "image", or "autolink".
	Kind string `json:"kind"`
	// Text is the text of the link, or the description of the image.
	Text string `json:"text"`
	// URL is the address that the link goes to.
	URL string `json:"url"`
	// Title is the title of the link, if it has one.
	Title string `json:"title,omitempty"`
	// Line is the line of the source that the link is on, counting from 1.
	Line int `json:"line"`
}

// A CodeBlock is a code block of a document.
type CodeBlock struct {
	// Language is the language of the code, or empty if the block names
	// none.
	Language string `json:"language"`
	// Info is the whole text after the opening fence.
	Info string `json:"info,omitempty"`
	// Code is the code, with a line break after each line.
	Code string `json:"code"`
	// Line and EndLine are the first and the last line of the block in the
	// source, counting from 1. For a fenced block, they are the lines of
	// the fences.
	Line    int `json:"line"`
	EndLine int `json:"end_line"`
}

// Stats holds the size of a document.
type Stats struct {
	Lines int `json:"lines"`
	Words int `json:"words"`
	// ReadingMinutes is the time to read the document, at 220 words in a
	// minute.
	ReadingMinutes int `json:"reading_minutes"`
}

// Info is a summary of the structure of a document.
type Info struct {
	Title       string      `json:"title"`
	FrontMatter string      `json:"front_matter,omitempty"`
	Stats       Stats       `json:"stats"`
	Outline     []Heading   `json:"outline"`
	Links       []Link      `json:"links"`
	CodeBlocks  []CodeBlock `json:"code_blocks"`
}

// defaultMarkdown is the parser of documents: CommonMark with the
// extensions of GitHub, definition lists, footnotes, and emoji.
var defaultMarkdown = sync.OnceValue(func() goldmark.Markdown {
	return newMarkdown(nil, true)
})

// newMarkdown returns a parser with the extensions.
func newMarkdown(extensions []goldmark.Extender, emojis bool) goldmark.Markdown {
	all := []goldmark.Extender{extension.GFM, extension.DefinitionList, extension.Footnote}
	if emojis {
		all = append(all, emoji.Emoji)
	}
	all = append(all, extensions...)
	return goldmark.New(goldmark.WithExtensions(all...))
}

// Parse parses the markdown source. Of the options, only those that change
// how markdown is read count here, such as [WithExtensions].
func Parse(source []byte, opts ...Option) *Document {
	cfg := newConfig(opts)
	return parse(source, cfg)
}

// parse parses the markdown source with the parser of the configuration.
func parse(source []byte, cfg *config) *Document {
	d := &Document{source: source, body: source, shared: &shared{code: map[ast.Node]*codeTokens{}}}

	// Front matter is data for other tools. It is not a part of the page.
	if _, end := findFrontMatter(source); end >= 0 {
		d.skipped = bytes.Count(source[:end], []byte("\n"))
		d.body = source[end:]
	}
	for i, c := range d.body {
		if c == '\n' {
			d.breaks = append(d.breaks, i)
		}
	}

	d.lines = d.skipped + len(d.breaks)
	if n := len(d.body); n > 0 && d.body[n-1] != '\n' {
		d.lines++
	}
	d.lines = max(d.lines, 1)
	d.from, d.to = 1, d.lines

	d.root = cfg.markdown().Parser().Parse(gmtext.NewReader(d.body))
	return d
}

// Source returns the markdown of the document. For a part of a document,
// it returns the lines of the part.
func (d *Document) Source() []byte {
	if d.whole() {
		return d.source
	}
	start := lineStart(d.source, d.from)
	end := lineStart(d.source, d.to+1)
	return d.source[start:end]
}

// lineStart returns the offset of the start of line n of the source,
// counting from 1. A line after the last one starts at the end.
func lineStart(source []byte, n int) int {
	offset := 0
	for line := 1; line < n; line++ {
		i := bytes.IndexByte(source[offset:], '\n')
		if i < 0 {
			return len(source)
		}
		offset += i + 1
	}
	return offset
}

// whole reports whether the document is not a part of a document.
func (d *Document) whole() bool {
	return d.from <= 1 && d.to >= d.lines
}

// FirstLine and LastLine return the first and the last line of the
// document in the source, counting from 1. For a whole document, the first
// line is 1.
func (d *Document) FirstLine() int { return d.from }

// LastLine returns the last line of the document in the source. See
// [Document.FirstLine].
func (d *Document) LastLine() int { return d.to }

// FrontMatter returns the front matter of the document, without the lines
// that mark it. It returns the empty string if the document has none, or
// if the document is a part that does not start at the top.
func (d *Document) FrontMatter() string {
	if d.from > 1 {
		return ""
	}
	data, _ := findFrontMatter(d.source)
	return data
}

// Title returns the title of the document: the title in its front matter,
// or else its first heading of level 1. It returns the empty string if the
// document has neither.
func (d *Document) Title() string {
	if m := frontMatterTitle.FindStringSubmatch(d.FrontMatter()); m != nil {
		return strings.Trim(m[1], `"'`)
	}
	for _, h := range d.Outline() {
		if h.Level == 1 {
			return h.Text
		}
	}
	return ""
}

// Stats returns the size of the document.
func (d *Document) Stats() Stats {
	words := len(bytes.Fields(d.Source()))
	return Stats{
		Lines:          d.to - d.from + 1,
		Words:          words,
		ReadingMinutes: (words + 219) / 220,
	}
}

// Info returns a summary of the structure of the document.
func (d *Document) Info() Info {
	// The lists are empty, not nil, so that their JSON is a list.
	info := Info{
		Title:       d.Title(),
		FrontMatter: d.FrontMatter(),
		Stats:       d.Stats(),
		Outline:     d.Outline(),
		Links:       d.Links(),
		CodeBlocks:  d.CodeBlocks(),
	}
	if info.Outline == nil {
		info.Outline = []Heading{}
	}
	if info.Links == nil {
		info.Links = []Link{}
	}
	if info.CodeBlocks == nil {
		info.CodeBlocks = []CodeBlock{}
	}
	return info
}

// Outline returns the headings of the document, in order.
func (d *Document) Outline() []Heading {
	d.shared.outlineOnce.Do(func() {
		d.shared.outline = d.buildOutline()
	})

	all := d.shared.outline
	if d.whole() {
		return append([]Heading(nil), all...)
	}
	var part []Heading
	for _, h := range all {
		if h.Line >= d.from && h.Line <= d.to {
			part = append(part, h)
		}
	}
	return part
}

// buildOutline finds the headings of the whole document.
func (d *Document) buildOutline() []Heading {
	var headings []Heading
	slugs := map[string]int{}
	_ = ast.Walk(d.root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			if n.Type() == ast.TypeInline {
				return ast.WalkSkipChildren, nil
			}
			return ast.WalkContinue, nil
		}

		title := plainText(h, d.body)
		slug := slugify(title)
		if count := slugs[slug]; count > 0 {
			slugs[slug] = count + 1
			slug = fmt.Sprintf("%s-%d", slug, count)
		} else {
			slugs[slug] = 1
		}
		headings = append(headings, Heading{Level: h.Level, Text: title, Slug: slug, Line: d.lineOf(h)})
		return ast.WalkSkipChildren, nil
	})

	// A section ends before the next heading that is not below it.
	var path []int // the headings that the current heading is below
	for i := range headings {
		h := &headings[i]
		h.EndLine = d.lines
		for _, next := range headings[i+1:] {
			if next.Level <= h.Level {
				h.EndLine = next.Line - 1
				break
			}
		}

		for len(path) > 0 && headings[path[len(path)-1]].Level >= h.Level {
			path = path[:len(path)-1]
		}
		for _, parent := range path {
			h.Path = append(h.Path, headings[parent].Text)
		}
		h.Path = append(h.Path, h.Text)
		path = append(path, i)
	}
	return headings
}

// slugify returns the name of a heading in links, made in the way of
// GitHub: small letters, hyphens for spaces, and no punctuation.
func slugify(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Links returns the links and the images of the document, in order.
func (d *Document) Links() []Link {
	var links []Link
	d.walk(func(n ast.Node) {
		switch n := n.(type) {
		case *ast.Link:
			links = append(links, Link{
				Kind: "link", Text: plainText(n, d.body), URL: string(n.Destination),
				Title: string(n.Title), Line: d.lineOf(n),
			})
		case *ast.Image:
			links = append(links, Link{
				Kind: "image", Text: plainText(n, d.body), URL: string(n.Destination),
				Title: string(n.Title), Line: d.lineOf(n),
			})
		case *ast.AutoLink:
			url := string(n.URL(d.body))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
				url = "mailto:" + url
			}
			links = append(links, Link{Kind: "autolink", Text: clean(string(n.Label(d.body))), URL: url, Line: d.lineOf(n)})
		}
	})
	return links
}

// CodeBlocks returns the code blocks of the document, in order.
func (d *Document) CodeBlocks() []CodeBlock {
	var blocks []CodeBlock
	d.walk(func(n ast.Node) {
		switch n := n.(type) {
		case *ast.FencedCodeBlock:
			block := CodeBlock{Language: string(n.Language(d.body)), Code: d.codeOf(n), Line: d.lineOf(n)}
			if n.Info != nil {
				block.Info = string(n.Info.Value(d.body))
			}
			block.Line, block.EndLine = d.fenceLines(n)
			blocks = append(blocks, block)
		case *ast.CodeBlock:
			line := d.lineOf(n)
			blocks = append(blocks, CodeBlock{Code: d.codeOf(n), Line: line, EndLine: line + max(0, n.Lines().Len()-1)})
		}
	})
	return blocks
}

// codeOf returns the code of a code block.
func (d *Document) codeOf(n ast.Node) string {
	var b strings.Builder
	lines := n.Lines()
	for i := range lines.Len() {
		segment := lines.At(i)
		b.Write(segment.Value(d.body))
	}
	return b.String()
}

// fenceLines returns the lines of the opening and of the closing fence of a
// fenced code block.
func (d *Document) fenceLines(n *ast.FencedCodeBlock) (first, last int) {
	lines := n.Lines()
	if lines.Len() == 0 {
		first = d.lineOf(n)
		// An empty block closes on the next line, if it closes.
		return first, min(first+1, d.lines)
	}
	first = d.lineAt(lines.At(0).Start) - 1
	last = d.lineAt(lines.At(lines.Len()-1).Start) + 1
	return first, min(last, d.lines)
}

// walk calls fn for each node of the document, or of the part of it, in
// order.
func (d *Document) walk(fn func(n ast.Node)) {
	for _, block := range d.blocks() {
		_ = ast.Walk(block, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				fn(n)
			}
			return ast.WalkContinue, nil
		})
	}
}

// blocks returns the top blocks of the document, or of the part of it.
func (d *Document) blocks() []ast.Node {
	var blocks []ast.Node
	for n := d.root.FirstChild(); n != nil; n = n.NextSibling() {
		if d.whole() {
			blocks = append(blocks, n)
			continue
		}
		// The footnotes come from all over the document.
		if n.Kind() == astext.KindFootnoteList {
			continue
		}
		// A block is in the part if some of its lines are. The block ends
		// before the blank lines that come before the next block.
		start := d.lineOf(n)
		end := d.lines
		if next := n.NextSibling(); next != nil && next.Kind() != astext.KindFootnoteList {
			end = d.lineOf(next) - 1
		}
		for end > start && d.blank(end) {
			end--
		}
		if start <= d.to && end >= d.from {
			blocks = append(blocks, n)
		}
	}
	return blocks
}

// blank reports whether line n of the source, counting from 1, has no
// text.
func (d *Document) blank(n int) bool {
	i := n - d.skipped - 1 // the index of the line in the body
	if i < 0 || i > len(d.breaks) {
		return true
	}
	start, end := 0, len(d.body)
	if i > 0 {
		start = d.breaks[i-1] + 1
	}
	if i < len(d.breaks) {
		end = d.breaks[i]
	}
	return len(bytes.TrimSpace(d.body[start:end])) == 0
}

// lineOf returns the line of the source, counting from 1, where the node n
// starts.
func (d *Document) lineOf(n ast.Node) int {
	pos := n.Pos()
	if pos < 0 && n.Type() == ast.TypeBlock && n.Lines() != nil && n.Lines().Len() > 0 {
		pos = n.Lines().At(0).Start
	}
	if pos < 0 {
		// A block without a position starts where its first child does.
		for c := n.FirstChild(); c != nil && pos < 0; c = c.FirstChild() {
			pos = c.Pos()
		}
	}
	switch {
	case pos >= 0:
		return d.lineAt(pos)
	case n.Parent() != nil:
		return d.lineOf(n.Parent())
	default:
		return 1
	}
}

// lineAt returns the line of the source, counting from 1, that holds the
// byte at offset pos of the body.
func (d *Document) lineAt(pos int) int {
	return sort.SearchInts(d.breaks, pos) + 1 + d.skipped
}

// Lines returns the part of the document from line from to line to of the
// source, counting from 1. The part holds the blocks that start in these
// lines. A line number that is out of range is moved into range.
func (d *Document) Lines(from, to int) *Document {
	part := *d
	part.from = min(max(from, 1), d.lines)
	part.to = min(max(to, part.from), d.lines)
	return &part
}

// Section returns the part of the document that the heading opens: the
// heading and all that is below it, up to the next heading of the same
// level or of a higher one.
//
// The query selects the heading. It can be:
//
//   - the slug of the heading, with or without "#", such as "#usage"
//   - the text of the heading, such as "Usage". Case does not count.
//   - a path of headings, such as "Install > macOS", to select a heading
//     that is below another one
//   - a part of the text of the heading, if only one heading has it
//
// If no heading matches, the error wraps [ErrSectionNotFound], and it
// names the nearest heading if one is near. If more than one heading
// matches, the error wraps [ErrAmbiguousSection], and it lists them.
func (d *Document) Section(query string) (*Document, error) {
	h, err := d.FindHeading(query)
	if err != nil {
		return nil, err
	}
	return d.Lines(h.Line, h.EndLine), nil
}

// FindHeading returns the heading that the query selects. See
// [Document.Section] for the form of the query.
func (d *Document) FindHeading(query string) (Heading, error) {
	outline := d.Outline()
	parts := strings.Split(query, ">")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	name := parts[len(parts)-1]
	parents := parts[:len(parts)-1]

	// The matches come in order of how exact they are. The first kind of
	// match that finds a heading wins.
	matchers := []func(h Heading) bool{
		func(h Heading) bool { return h.Slug == strings.TrimPrefix(name, "#") },
		func(h Heading) bool { return strings.EqualFold(h.Text, name) },
		func(h Heading) bool { return h.Slug == slugify(name) },
		func(h Heading) bool { return strings.Contains(strings.ToLower(h.Text), strings.ToLower(name)) },
	}
	if strings.HasPrefix(name, "#") {
		matchers = matchers[:1]
	}
	for _, matches := range matchers {
		var found []Heading
		for _, h := range outline {
			if matches(h) && underParents(h, parents) {
				found = append(found, h)
			}
		}
		switch len(found) {
		case 0:
			continue
		case 1:
			return found[0], nil
		default:
			var list strings.Builder
			for _, h := range found {
				fmt.Fprintf(&list, "\n  line %d: %s", h.Line, strings.Join(h.Path, " > "))
			}
			return Heading{}, fmt.Errorf("%w: %q matches %d headings. Use a path to select one:%s",
				ErrAmbiguousSection, query, len(found), list.String())
		}
	}

	if len(outline) == 0 {
		return Heading{}, fmt.Errorf("%w: %q. The document has no headings", ErrSectionNotFound, query)
	}
	names := make([]string, len(outline))
	for i, h := range outline {
		names[i] = h.Text
	}
	if best := suggest.Closest(name, names); best != "" {
		return Heading{}, fmt.Errorf("%w: %q. Did you mean %q?", ErrSectionNotFound, query, best)
	}
	return Heading{}, fmt.Errorf("%w: %q", ErrSectionNotFound, query)
}

// underParents reports whether the heading is below headings that match
// the parents, in order.
func underParents(h Heading, parents []string) bool {
	above := h.Path[:len(h.Path)-1]
	for _, parent := range parents {
		found := false
		for i, title := range above {
			if strings.EqualFold(title, parent) || slugify(title) == slugify(parent) ||
				strings.Contains(strings.ToLower(title), strings.ToLower(parent)) {
				above = above[i+1:]
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// HeadingAt returns the heading of the section that holds the line of the
// source, and false if the line is before the first heading.
func (d *Document) HeadingAt(line int) (Heading, bool) {
	d.shared.outlineOnce.Do(func() {
		d.shared.outline = d.buildOutline()
	})
	outline := d.shared.outline
	i := sort.Search(len(outline), func(i int) bool { return outline[i].Line > line })
	if i == 0 {
		return Heading{}, false
	}
	return outline[i-1], true
}
