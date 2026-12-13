# Folio

Read markdown in the terminal, set like a book.

![Folio shows a document in the pager](docs/images/pager.png)

Folio shows a markdown document as a calm column of text in the middle of
the terminal. Coding agents control it: they show you their plans,
reports, and long answers in it, without a file, and you read them with
the best reading experience that a terminal can give. It is also a
plain-text reader for scripts, and a Go library that you can change in
every detail.

- **Fast.** Folio has its own layout engine. It prints a 500 KB document in
  0.05 seconds. [Glow](https://github.com/charmbracelet/glow) takes 2.3
  seconds for the same document.
- **More than 70 themes.** The themes come from the themes of the
  [Zed](https://zed.dev) editor: Catppuccin, Tokyo Night, Gruvbox, GitHub,
  One, Dracula, and more. Folio can import any other Zed theme.
- **A pager that helps you read.** Search as you type, go to a heading from
  the outline, try the themes on your document, and edit the file at the
  line that you read. The page follows the file while you edit it.
- **Made for agents.** An agent runs `folio show` to show you a document.
  The viewer opens in a new pane, keeps each document, and updates a
  document in place. The agent can scroll the viewer and read what you
  select. Folio is an MCP server too.
- **A reader for agents.** Folio prints the outline of a document, one
  section, or a range of lines, with the line numbers of the file. It can
  describe a document as JSON.
- **A library to build on.** Render markdown, read the structure of a
  document, and draw parts of the page yourself, such as diagrams.

## Contents

- [Installation](#installation)
- [Use](#use)
- [The pager](#the-pager)
- [For coding agents](#for-coding-agents)
- [Themes](#themes)
- [Configuration](#configuration)
- [The Go library](#the-go-library)
- [Speed](#speed)
- [More documentation](#more-documentation)

## Installation

Folio needs Go 1.26 or later.

```sh
go install github.com/ahm3tj4f/folio/cmd/folio@latest
```

## Use

```sh
folio README.md               # read a file in the pager
folio docs                    # read the README of a directory
folio https://example.com/a.md  # read a document from the web
cat notes.md | folio          # read from stdin
folio -p README.md            # print the page, without the pager
folio -t tokyo-night README.md  # read in a theme
folio -s install README.md    # read only the section "Install"
```

When the output is a terminal, folio opens the pager. When the output is a
pipe or a file, folio prints the page as plain text, without colors. Thus
`folio README.md | less` and `folio README.md > page.txt` work as you
expect.

Folio reads files with front matter, GitHub alerts, tables, task lists,
footnotes, definition lists, emoji shortcodes such as `:rocket:`, and the
common HTML elements of README files.

## The pager

| Key                             | Action                                     |
| ------------------------------- | ------------------------------------------ |
| `j` `k`, `↓` `↑`                | Scroll down, up                            |
| `f` `b`, `pgdn` `pgup`, `space` | Page down, up                              |
| `d` `u`                         | Half page down, up                         |
| `g` `G`, `home` `end`           | Top, bottom                                |
| `/`                             | Search                                     |
| `n` `N`                         | Next match, previous match                 |
| `o`                             | Open the outline: go to a heading          |
| `]` `[`                         | Next heading, previous heading             |
| `tab` `shift+tab`               | Next document, previous document           |
| `D`                             | List the documents                         |
| `t`                             | Switch between the dark and light themes   |
| `T`                             | Choose a theme                             |
| `e`                             | Edit the file at the line at the top       |
| `c`                             | Copy the selection, or else the markdown   |
| Drag with the mouse             | Select text and copy it                    |
| Double click, triple click      | Select a word, select a line               |
| `r`                             | Reload                                     |
| `esc`                           | Clear the selection or the search          |
| `?`                             | Help                                       |
| `q`                             | Quit                                       |

The pager scrolls as the full-screen mode of [pi](https://pi.dev) does:

- In a local terminal on macOS, each event of the wheel or the trackpad
  scrolls one line. macOS makes the scroll faster when you move faster.
- In other terminals, and over ssh, the scroll follows the speed of the
  wheel. One notch scrolls one line, and a fast spin scrolls up to six
  lines for each notch.
- Hold alt while you turn the wheel to scroll five times as far.
- A page down keeps the last 4 lines of the page on the screen, so you do
  not lose your place. A page up does the same.

The pager uses the mouse, so that the wheel can scroll. It selects text
as pi does too:

- A click selects nothing.
- A drag selects text, from the character where you pressed the button
  to the character under the mouse.
- A double click selects a word. Paths and addresses, such as
  `example.com/a-b`, count as one word. A triple click selects a line.
  If you drag after a double or a triple click, the selection grows by
  whole words or whole lines.
- If you drag to the top or the bottom row of the page, the page
  scrolls.
- When you release the button, folio copies the text.
- A click on a link opens it in the browser. This applies to links that
  start with `https://`, `http://`, or `mailto:`, when `--links hyperlink`
  is set.

Press `esc` to clear the selection. To let the terminal select text,
start folio with `--mouse=false` or set `FOLIO_ENABLE_MOUSE=false`. Many
terminals also use their own selection when you hold a key, such as
Shift, while you drag.

Folio copies to the clipboard of the system. Over ssh, it also sends the
text to the terminal (OSC 52), so the text gets to the clipboard of your
computer. Set `FOLIO_CLIPBOARD_OSC52=1` to do this in other cases, such as
in a container.

The search ignores case, unless the query has a capital letter. In the
outline and in the list of themes, type to filter the list. The page shows
the selected heading or theme while you move through the list. Press
`enter` to keep it, or `esc` to go back.

![The outline of a document in the pager](docs/images/outline.png)

## For coding agents

### Show documents to you

When an agent writes a plan, a report, or a long explanation, it shows it
in the viewer, without a file:

```sh
folio show <<'EOF'
# Plan for the cache
...
EOF
```

If the viewer is not open, `folio show` opens it in a new pane of Rex,
tmux, zellij, WezTerm, or kitty. In other terminals, run `folio viewer`.
The viewer keeps each document. Press `tab` to go to the next one, and
`D` to list them.

```sh
folio show --id plan --append <<< "- one more step"  # add to a document
folio viewer goto "Risks"                           # scroll to a section
folio viewer status --json                          # what you read and select
```

A document with the same ID changes in place, and you stay where you are.
When you select text with the mouse, the agent can read it with
`folio viewer status`. Thus, you can ask the agent about "this part".

Agents that speak the Model Context Protocol get the same functions as
tools. For Claude Code:

```sh
claude mcp add folio -- folio mcp
```

### Read documents

An agent reads a long document best in parts. Folio gives the structure
first, and then the part that the agent needs:

```sh
folio outline README.md            # the headings, with their line numbers
folio info --json README.md        # the title, size, outline, links, and code
folio -s "Usage" --raw README.md   # the markdown of one section
folio -L 40:80 --raw README.md     # the markdown of lines 40 to 80
folio code -i 2 README.md          # the code of the second code block
folio grep timeout README.md       # matching lines, with their sections
```

Line numbers are always the line numbers of the whole file, so an agent
can edit the file at the right line. To tell an agent about folio, add the
guide of folio to the instructions of your project:

```sh
folio agents >> AGENTS.md
```

The guide tells the agent to show its documents in the viewer, and to read
long files in parts. See [docs/agents.md](docs/agents.md) for the JSON
output and the exit codes.

## Themes

```sh
folio themes                   # list the themes, with their colors
folio themes preview gruvbox-light catppuccin-mocha
folio themes show tokyo-night  # print a theme as JSON
```

![Six of the themes of folio](docs/images/themes.png)

A theme file extends another theme, and sets only what is different. This
file makes Tokyo Night with orange headings, a rule below each section
heading, and numbered lines in code blocks:

```jsonc
{
  "$schema": "https://raw.githubusercontent.com/ahm3tj4f/folio/main/docs/schema/theme.schema.json",
  "name": "Night Shift",
  "extends": "tokyo-night",
  "palette": { "accent": "orange" },
  "h2": { "rule": "below" },
  "code_block": { "line_numbers": true }
}
```

Put theme files in `~/.config/folio/themes`. Then use the theme by its
name, as in `folio -t night-shift`. To start a theme, run
`folio themes new "Night Shift" --from tokyo-night`. To import a Zed theme,
run `folio themes import FILE`.

See [docs/themes.md](docs/themes.md) for a guide to themes, and
[docs/theme-reference.md](docs/theme-reference.md) for all the keys.

## Configuration

Run `folio config init` to write a config file with the default settings.
Run `folio config` to see the settings and where they come from.

| Config key    | Environment variable | Flag            | Default         |
| ------------- | -------------------- | --------------- | --------------- |
| `theme`       | `FOLIO_THEME`        | `-t`, `--theme` | `auto`          |
| `dark_theme`  | `FOLIO_DARK_THEME`   |                 | `flexoki-dark`  |
| `light_theme` | `FOLIO_LIGHT_THEME`  |                 | `flexoki-light` |
| `width`       | `FOLIO_WIDTH`        | `-w`, `--width` | `78`            |
| `mouse`       | `FOLIO_ENABLE_MOUSE` | `-m`, `--mouse` | `true`          |
| `links`       | `FOLIO_LINKS`        | `--links`       | `inline`        |
| `style`       |                      |                 |                 |

A flag wins over an environment variable, and an environment variable wins
over the config file. The theme `auto` follows the appearance of macOS. On
other systems, it follows the background of the terminal. The key `style`
holds a part of a theme that folio puts on top of each theme.

The config file is `~/.config/folio/config.json`. If you set
`$XDG_CONFIG_HOME` or `$FOLIO_CONFIG_DIR`, folio uses the `folio` directory
in it. See [docs/cli.md](docs/cli.md) for all the commands and flags.

## The Go library

```go
import "github.com/ahm3tj4f/folio"

// The short way.
out, err := folio.RenderString("# Hello\n\nSome *markdown*.")

// A renderer, made one time and used for many documents.
r, err := folio.New(
	folio.WithThemeName("tokyo-night"),
	folio.WithWidth(72),
	folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
)
page, err := r.Render(source)
page.WriteTo(os.Stdout)

// The structure of a document, and one section of it.
doc := folio.Parse(source)
for _, h := range doc.Outline() {
	fmt.Println(h.Line, h.Text)
}
install, err := doc.Section("Install > macOS")
page, err = r.RenderDocument(install)
```

The library lets you change each part of the page. Some examples:

- Change the theme in code with `theme.Patch`, or make a theme from a
  palette of 17 colors with `folio.NewTheme`.
- Draw some code blocks yourself, such as `mermaid` diagrams, with
  `folio.WithCodeBlock`.
- Draw any block or inline element yourself with `folio.WithBlock` and
  `folio.WithInline`.
- Add goldmark extensions to the parser with `folio.WithExtensions`.
- Show links as terminal hyperlinks with `folio.WithLinks`.

See [docs/library.md](docs/library.md) for a guide, and the
[package documentation](https://pkg.go.dev/github.com/ahm3tj4f/folio) for
the API.

## Speed

Folio parses a document one time, and it highlights the code blocks in
parallel. It lays out the page itself, and it makes the escape sequence of
each style only one time. When the pager changes the width of the page, it
uses the parsed document and the highlighted code again.

These are the times to print documents on an Apple M4 Pro, with
`folio -p` and `glow -s dark`:

| Document                         | Folio         | Glow 3.1      |
| -------------------------------- | ------------- | ------------- |
| `testdata/kitchen.md`, 2 KB      | 0.01 s        | 0.01 s        |
| The same text 300 times, 500 KB  | 0.05 s, 53 MB | 2.3 s, 201 MB |

Run `go test -bench . -benchmem` to see the benchmarks of the library.

## More documentation

- [docs/cli.md](docs/cli.md): the commands, the flags, and the exit codes.
- [docs/themes.md](docs/themes.md): how to use, make, and import themes.
- [docs/theme-reference.md](docs/theme-reference.md): all the keys of a
  theme file.
- [docs/library.md](docs/library.md): how to use folio in a Go program.
- [docs/agents.md](docs/agents.md): how coding agents can read documents
  with folio.

## Credits

Folio uses [Goldmark](https://github.com/yuin/goldmark) to parse markdown,
[Chroma](https://github.com/alecthomas/chroma) to highlight code, and
[Bubble Tea](https://github.com/charmbracelet/bubbletea) for the pager. Its
standard theme is [Flexoki](https://stephango.com/flexoki) by Steph Ango.
The other themes come from Zed and from the authors of Zed themes. Each
theme file names its author and its source.
