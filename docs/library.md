# The Go library

The package `github.com/ahm3tj4f/folio` renders markdown for the terminal,
and it reads the structure of markdown documents. The `folio` command uses
only this package and a pager. Thus, a Go program can do all that the
command does.

This guide shows the main parts of the package. The
[package documentation](https://pkg.go.dev/github.com/ahm3tj4f/folio) has
the full API and examples that run.

```sh
go get github.com/ahm3tj4f/folio
```

## Render a document

`RenderString` renders markdown with the standard options:

```go
out, err := folio.RenderString("# Hello\n\nSome *markdown*.")
fmt.Print(out)
```

To render more than one document, make a `Renderer` one time. A renderer
compiles its theme one time. It does not change after `New`, and more than
one goroutine can use it at the same time.

```go
r, err := folio.New(
	folio.WithThemeName("tokyo-night"),
	folio.WithWidth(72),
	folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
)
if err != nil {
	return err
}
page, err := r.Render(source)
if err != nil {
	log.Print(err) // the page has the rest of the document
}
page.WriteTo(os.Stdout)
```

If a part of a document cannot be rendered, the renderer renders the
other parts. It returns the page and the first error.

`r.With(opts...)` returns a new renderer with the options of `r` and the
new options. Use it to change the width or the theme. The renderer `r`
does not change.

### Options

| Option                       | Effect                                                         |
| ---------------------------- | -------------------------------------------------------------- |
| `WithTheme(theme)`           | Use the theme. The renderer keeps a copy.                      |
| `WithThemeName(name)`        | Use the theme with the name, or the theme file at the path.    |
| `WithWidth(n)`               | Make the text column `n` cells wide. The default is 80.        |
| `WithColorProfile(p)`        | Write colors for the profile: `TrueColor`, `ANSI256`, `ANSI`, `ASCII`, or `NoTTY`. |
| `WithLinks(mode)`            | Show links `LinksInline`, `LinksHyperlink`, or `LinksHidden`.  |
| `WithTitle(title)`           | Show a title above the page, such as the name of the file.     |
| `WithPaper(true)`            | Paint the background color of the theme behind each line.      |
| `WithMargin(n)`              | Add `n` blank lines above and below the page.                  |
| `WithTabWidth(n)`            | Expand a tab in code to `n` spaces. The default is 4.          |
| `WithEmoji(false)`           | Show emoji shortcodes, such as `:rocket:`, as text.            |
| `WithExtensions(ext...)`     | Add goldmark extensions to the parser.                         |
| `WithBlock`, `WithInline`, `WithCodeBlock` | Draw a part of the page yourself. See [Draw parts yourself](#draw-parts-yourself). |

The profile `NoTTY` gives plain text without escape sequences. In plain
text, folio puts backticks around inline code and `#` before headings
that have no other mark. Thus, the text keeps the meaning of the styles.

## Pages

A `Page` holds the lines of the rendered document. No line is wider than
`page.Width` cells.

| Method               | Result                                                      |
| -------------------- | ----------------------------------------------------------- |
| `page.Lines`         | The styled lines.                                           |
| `page.String()`      | The lines, each with a line break.                          |
| `page.WriteTo(w)`    | Write the lines to `w`.                                     |
| `page.Indent(n)`     | The lines with `n` spaces before each line that has text.   |
| `page.SourceLine(i)` | The line of the source that line `i` of the page shows.     |
| `page.LineOf(n)`     | The first line of the page that shows line `n` of the source. |

`SourceLine` and `LineOf` let a pager keep the same text in view when the
width changes, and open an editor at the line that the reader sees.

To put the column in the middle of a terminal, use `Measure` and `Margin`:

```go
width, _, _ := term.GetSize(int(os.Stdout.Fd()))
measure := folio.Measure(width, 78) // at most 78 cells, with space at each side
r, _ := folio.New(folio.WithWidth(measure))
page, _ := r.Render(source)
for _, line := range page.Indent(folio.Margin(width, measure)) {
	fmt.Println(line)
}
```

With `WithPaper(true)`, each line of the page has the background color of
the theme. `r.Paint(line, width)` paints a line to the full width of the
screen, so the color fills the space around the column too.

## Read the structure of a document

`Parse` reads a document without rendering it. A `Document` does not
change after `Parse`, and more than one goroutine can use it at the same
time.

```go
doc := folio.Parse(source)

fmt.Println(doc.Title(), doc.Stats().Words)
for _, h := range doc.Outline() {
	fmt.Println(h.Line, strings.Join(h.Path, " > "))
}
for _, link := range doc.Links() {
	fmt.Println(link.Line, link.URL)
}
for _, block := range doc.CodeBlocks() {
	fmt.Println(block.Line, block.Language)
}
```

| Method                  | Result                                                          |
| ----------------------- | --------------------------------------------------------------- |
| `doc.Outline()`         | The headings, with their levels, slugs, lines, and paths.       |
| `doc.Links()`           | The links, images, and plain addresses, with their lines.       |
| `doc.CodeBlocks()`      | The code blocks, with their languages, code, and lines.         |
| `doc.Stats()`           | The number of lines and words, and the minutes to read.         |
| `doc.Info()`            | All of the above, and the title and the front matter, in one value. |
| `doc.Title()`           | The title in the front matter, or else the text of the first heading of level 1. |
| `doc.FrontMatter()`     | The YAML or TOML front matter, without its fences.              |
| `doc.Section(query)`    | The part of the document under a heading.                       |
| `doc.Lines(from, to)`   | The part of the document from line `from` to line `to`.         |
| `doc.FindHeading(query)`| The heading that the query selects.                             |
| `doc.HeadingAt(line)`   | The heading of the section that the line is in.                 |
| `doc.Source()`          | The markdown of the document or of the part.                    |

All the values have JSON tags, so a program can send them to another
program as JSON.

### Parts of a document

`Section` and `Lines` return a part of the document. A part is a
`Document` too, so it has an outline, links, code blocks, and a source of
its own. Render a part with `RenderDocument`:

```go
install, err := doc.Section("Install > macOS")
switch {
case errors.Is(err, folio.ErrSectionNotFound):
	// No heading matches. The error names the nearest heading.
case errors.Is(err, folio.ErrAmbiguousSection):
	// More than one heading matches. The error lists them.
}
page, err := r.RenderDocument(install)
```

A part keeps the line numbers of the whole document. The footnotes that a
part refers to are shown at the end of the part.

A section query can be a slug (`#usage`), the text of a heading, a path
such as `Install > macOS`, or a part of the text of one heading only.

A renderer that renders the same `Document` again uses the work that it
did before. For example, it does not highlight the code again. Thus, parse
a document one time, and render it again when the width changes.

## Themes

### Get a theme

```go
theme, err := folio.LookupTheme("gruvbox-dark") // a theme of the list
theme, err = folio.LoadTheme("themes/mine.json") // a theme file, or a name
theme = folio.DefaultTheme(folio.Light)          // Flexoki Light
```

`Themes()` lists the themes, with their names, appearances, authors, and
sources. `LookupTheme` accepts the ID of a theme, such as `tokyo-night`,
or its name, such as `Tokyo Night`. If no theme has the name, the error
wraps `ErrThemeNotFound` and gives the nearest name.

### Change a theme

A `Theme` is a struct. Change its fields, and give it to `WithTheme`:

```go
theme := folio.DefaultTheme(folio.Dark)
theme.Palette.Accent = "#FF9E64"
theme.H2.Rule = folio.RuleBelow
theme.Table.Border = folio.BorderRounded
theme.Syntax["comment"] = folio.Style{Color: "faint", Italic: true}

r, err := folio.New(folio.WithTheme(theme))
```

`New` checks the theme. It returns an error that names each color that is
not valid.

`theme.Patch` changes a theme with the JSON of a theme file. It returns a
new theme:

```go
theme, err = theme.Patch([]byte(`{"heading": {"uppercase": true}}`))
```

### Make a theme

`NewTheme` makes a theme with the standard layout in the colors of a
palette:

```go
theme := folio.NewTheme("Sea", folio.Dark, folio.Palette{
	Paper: "#0B1D2A", Panel: "#12283A", Highlight: "#1E3D55",
	Text: "#C9D6DF", Strong: "#FFFFFF", Muted: "#8FA3B1", Faint: "#5A7184",
	Accent: "cyan", Link: "blue",
	Red: "#E5737A", Orange: "#E89F65", Yellow: "#E6C47A", Green: "#8CC79A",
	Cyan: "#6CC5D0", Blue: "#6FA8DC", Purple: "#A99BE0", Magenta: "#D48BC2",
})
```

### Add themes to the list

| Function                  | Effect                                                     |
| ------------------------- | ---------------------------------------------------------- |
| `RegisterTheme(theme)`    | Add the theme to the list. A theme with the same ID is replaced. |
| `AddThemeDir(dir)`        | Add the theme files of the directory. Folio reads a file when a program uses its theme. |
| `ParseTheme(data)`        | Read a theme file. The file can extend a theme of the list. |
| `ThemesFromZed(data)`     | Change a Zed theme file into themes of folio.              |

### Write a theme

`theme.JSON()` returns the theme as a full theme file. `theme.DiffJSON(base)`
returns a short file that extends `base` and holds only the changes.
`ThemeSchema()` returns the JSON schema of theme files.

See [themes.md](themes.md) for the form of theme files.

## Draw parts yourself

Three options let a program draw parts of the page:

| Option                          | Draws                                                          |
| ------------------------------- | -------------------------------------------------------------- |
| `WithCodeBlock(language, fn)`   | The code blocks of a language. The language `*` is all code blocks. |
| `WithBlock(kind, fn)`           | The block nodes of a kind, such as `ast.KindHeading`.          |
| `WithInline(kind, fn)`          | The inline nodes of a kind, such as `ast.KindEmphasis`.        |

The kinds are the node kinds of
[goldmark](https://pkg.go.dev/github.com/yuin/goldmark/ast), or the kinds
of the nodes of a goldmark extension.

If a function returns `false` or `nil`, folio draws the part in the usual
way. Thus, a function can draw only the parts that it knows.

This function draws `mermaid` code blocks with an external tool. The
tool `diagram` stands for a tool of your choice that reads a diagram on
stdin and writes text. If the tool fails, folio shows the code:

```go
mermaid := func(ctx *folio.Context, block folio.CodeBlock) ([]string, bool) {
	cmd := exec.Command("diagram", "--width", strconv.Itoa(ctx.Width()))
	cmd.Stdin = strings.NewReader(block.Code)
	out, err := cmd.Output()
	if err != nil {
		ctx.Fail(err) // Render returns the error, and the page shows the code
		return nil, false
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		lines = append(lines, ctx.Styled(line, folio.Style{Color: "accent"}))
	}
	return lines, true
}
r, err := folio.New(folio.WithCodeBlock("mermaid", mermaid))
```

The lines must fit in `ctx.Width()` cells. Folio cuts a line that is
wider. A line can have line breaks: folio splits it into more lines. A
`Context` gives the function the tools of folio:

| Method                        | Result                                                     |
| ----------------------------- | ---------------------------------------------------------- |
| `ctx.Width()`                 | The width that the lines can have.                         |
| `ctx.Theme()`                 | The theme of the page.                                     |
| `ctx.ColorProfile()`          | The color profile of the page.                             |
| `ctx.Styled(text, style)`     | The text in a style. Colors can be names of the palette.   |
| `ctx.Wrap(text, style, width)`| The text, cut into styled lines that fit in the width.     |
| `ctx.Render(node, width)`     | The lines that folio draws for a node, such as a child of the node. |
| `ctx.Highlight(code, lang)`   | The code, highlighted in the colors of the theme, one string per line. |
| `ctx.Text(node)`              | The text of a node, without styles.                        |
| `ctx.Line(node)`              | The line of the source that a node starts on.              |
| `ctx.Source()`                | The source of the document.                                |
| `ctx.Fail(err)`               | Report an error. The render continues.                     |

An `InlineFunc` returns `Span` values. A span has a text, a style, and an
optional link. Folio wraps the spans with the text around them.

## Use the theme in your program

A program that shows other things around a page can use the colors of the
page:

| Method                  | Result                                                        |
| ----------------------- | ------------------------------------------------------------- |
| `r.Styled(text, style)` | The text in a style, for the color profile of the renderer.   |
| `r.Color(color)`        | A color as `#RRGGBB`. The color can be a name of the palette. |
| `r.Theme()`             | A copy of the theme. `Theme().Pager` has the styles of a pager. |

The pager of the `folio` command uses these methods for its status line,
its help, and its lists.

## Other functions

| Function                | Result                                                     |
| ----------------------- | ---------------------------------------------------------- |
| `StringWidth(text)`     | The width of a styled text in cells.                       |
| `Strip(text)`           | The text without escape sequences.                         |
| `Languages()`           | The names of the languages that folio can highlight.       |
| `SyntaxNames()`         | The keys of `Theme.Syntax`.                                |
| `DetectColorProfile(w, env)` | The color profile of an output, from the environment. |
