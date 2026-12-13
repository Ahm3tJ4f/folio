// Package folio renders markdown for the terminal, set like a book, and
// reads the structure of markdown documents.
//
// # Rendering
//
// The short way renders a document with the standard options:
//
//	out, err := folio.RenderString("# Hello\n\nSome *markdown*.")
//
// To render more than one document, make a [Renderer] once and use it
// again. It keeps what it has learned about its theme, and it is safe to
// use from more than one goroutine:
//
//	r, err := folio.New(
//		folio.WithThemeName("tokyo-night"),
//		folio.WithWidth(72),
//		folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
//	)
//	page, err := r.Render(source)
//	page.WriteTo(os.Stdout)
//
// A [Page] is a list of styled lines, each at most [Page.Width] cells wide.
// Each line knows the line of the source that it shows ([Page.SourceLine]),
// so a pager can open an editor at the line that the reader sees.
//
// If a part of a document fails to render, the renderer draws the rest and
// returns the page with the first error. A page is never lost for one bad
// part.
//
// # Documents
//
// [Parse] reads the structure of a document without rendering it: its
// outline, links, code blocks, front matter, and size. A [Document] can
// give a part of itself, such as one section, which renders and reports
// on its own:
//
//	doc := folio.Parse(source)
//	for _, h := range doc.Outline() {
//		fmt.Println(h.Line, h.Path)
//	}
//	usage, err := doc.Section("Install > macOS")
//	page, err := r.RenderDocument(usage)
//
// Line numbers are always those of the whole source, so a program, or a
// coding agent, can read a part of a long document and then edit the file
// at the right line.
//
// # Themes
//
// A [Theme] has three layers. A [Palette] gives names to 17 colors. The
// styles of the parts of a page, such as [Theme.H2] or [Theme.CodeBlock],
// refer to these names. And [Theme.Syntax] colors code. To make a theme,
// it is often enough to change the palette.
//
// Folio has more than seventy themes built in, such as Catppuccin, Tokyo
// Night, and Gruvbox. [Themes] lists them, and [LookupTheme] finds one by
// name:
//
//	theme, err := folio.LookupTheme("gruvbox-dark")
//
// A theme file is JSON, with comments if you want. It extends another
// theme and holds only what is different. See [ParseTheme]:
//
//	{
//	  "name": "Night Shift",
//	  "extends": "tokyo-night",
//	  "palette": { "accent": "#FF9E64" },
//	  "h2": { "rule": "below" },
//	  "code_block": { "line_numbers": true }
//	}
//
// [Theme.Patch] changes a theme in code in the same way, and [AddThemeDir]
// adds the theme files of a directory to the list of themes. Add the
// directory again after its files change, to read them again.
// [ThemeReference] and [ThemeSchema] describe every key of a theme file,
// for people and for programs, such as coding agents, that write themes.
//
// # Extensions
//
// [WithBlock], [WithInline], and [WithCodeBlock] let a program draw parts
// of a page itself, for example to draw diagrams from mermaid code
// blocks. A [Context] gives such a function the width, the theme, and the
// ways of folio to style and to wrap text. [WithExtensions] adds goldmark
// extensions to the parser.
package folio
