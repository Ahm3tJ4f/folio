<p align="center">
  <img src="docs/images/banner.svg" alt="folio: markdown, set like a book. A reader for people, a writer for agents." width="640">
</p>

<p align="center">
  <a href="https://github.com/Ahm3tJ4f/folio/actions/workflows/build.yml"><img src="https://github.com/Ahm3tJ4f/folio/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="https://github.com/Ahm3tJ4f/folio/releases/latest"><img src="https://img.shields.io/github/v/release/Ahm3tJ4f/folio" alt="Latest release"></a>
  <a href="https://pkg.go.dev/github.com/ahm3tj4f/folio"><img src="https://pkg.go.dev/badge/github.com/ahm3tj4f/folio.svg" alt="Go reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Ahm3tJ4f/folio" alt="MIT license"></a>
</p>

Folio is a markdown reader for the terminal that you make your own. It
sets a document like a page of a book: one calm column of text, real
typography, and 71 themes to start from. Then you, or your coding agent,
change any part of the page, and the page shows it at once. It also gives
your agent a place to put the things it writes for you to read.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Ahm3tJ4f/folio/main/install.sh | sh
```

With Go 1.26 or later:

```sh
go install github.com/ahm3tj4f/folio/cmd/folio@latest
```

Builds for macOS, Linux and Windows are on the
[releases page](https://github.com/Ahm3tJ4f/folio/releases).

## Make it yours

Tell your coding agent how you like to read, and it sets it for you. Folio
checks each change, keeps it in your settings, and shows it at once on the
page that is open.

<p align="center">
  <img src="docs/images/style.svg" alt="You tell an agent how you like your documents, and folio shows each change at once" width="820">
</p>

Or set it yourself:

```sh
folio style set h2.color=blue h2.uppercase=true table.border=rounded
folio style set 'list.bullets=["▸","–"]' code_block.line_numbers=true
folio style set layout.justify=true layout.paragraph_indent=3 layout.paragraph_spacing=0
folio config set width 64             # the widest column of text
folio style reset h2                  # take a part back
folio themes reference                # every part that you can change
```

Your style sits on top of every theme, so it stays when you change the
theme. Headings, lists, quotes, alerts, tables, code, links, and the pager
each have keys for their colors, marks, rules, borders, and space. The
layout sets the margins, the space between paragraphs, indented
paragraphs, and justified text, so a page can read like a book.

All of it lives in one file, `~/.config/folio/config.json`, which every
run of folio reads: the pager, the viewer that your agent shows documents
in, and the plain text that folio prints in a pipe.

## Read

```sh
folio README.md                 # a file
folio docs                      # the README of a folder
folio https://example.com/a.md  # a page on the web
cat notes.md | folio            # stdin
```

<p align="center">
  <img src="docs/images/reading.svg" alt="folio scrolls a README with the mouse wheel, searches it, and jumps to a heading from the outline" width="820">
</p>

Scroll with the wheel or the keys, search as you type, jump to any heading,
and drag over text to copy it. The heading of the section you read stays
at the top. The page follows the file while you edit it, and `e` opens
your editor at the line you are reading.

| Key                  | Does                                |
| -------------------- | ----------------------------------- |
| `j` `k`, wheel       | Scroll                              |
| `space` `b`          | Page down, page up                  |
| `/` `n` `N`          | Search, next match, previous match  |
| `o` `[` `]`          | Outline, previous and next heading  |
| `p`                  | Pin headings on and off             |
| `T` `t`              | Pick a theme, switch dark and light |
| `e`                  | Edit the file                       |
| drag, double click   | Select and copy                     |
| `?`                  | All the keys                        |

When the output is not a terminal, folio prints plain text instead, so
`folio notes.md | less` and `folio notes.md > notes.txt` do what you
expect.

## Themes

Folio has 71 themes: Catppuccin, Tokyo Night, Gruvbox, GitHub, One,
Dracula, Ayu, Nightfox, and many more. Press `T` and try them on the page
that you are reading. Flexoki, the default, draws its headings in big
letters. Any theme can, with the key `size`.

<p align="center">
  <img src="docs/images/picker.svg" alt="The list of themes: the page takes each theme as you move through the list" width="820">
</p>

```sh
folio themes                          # every theme, with its colors
folio -t tokyo-night README.md        # read in one
folio themes new mine --from dracula  # start your own
```

A theme file can extend another theme and change only what you want:

```jsonc
{
  "$schema": "https://raw.githubusercontent.com/Ahm3tJ4f/folio/main/docs/schema/theme.schema.json",
  "name": "Night Shift",
  "extends": "tokyo-night",
  "palette": { "accent": "orange" },
  "h2": { "rule": "below" },
  "code_block": { "line_numbers": true }
}
```

<p align="center">
  <img src="docs/images/gallery.svg" alt="Nine of the themes of folio" width="820">
</p>

The [theme guide](docs/themes.md) shows how to make one, and the
[reference](docs/theme-reference.md) lists every key.

## For coding agents

Agents write a lot of markdown that is hard to read in a chat: plans,
reviews, long answers. With folio, the agent shows it in a viewer beside
it, and you read it there.

```sh
folio show <<'EOF'
# Plan: faster search
...
EOF
```

<p align="center">
  <img src="docs/images/agents.svg" alt="An agent shows a plan in the folio viewer, adds results to it, and reads the line that the user selected" width="820">
</p>

The viewer opens on its own in tmux, zellij, WezTerm, kitty and Rex. The
agent can change a document in place with `--id`, add to it with
`--append`, and scroll the viewer with `folio viewer goto`.
`folio viewer status` tells it which section you are on and what you
selected, so "explain this part" means the part that you highlighted.

To tell your agent about folio, add the short guide to the instructions
of your project. The agent then uses the commands of folio, and needs
nothing else:

```sh
folio agents >> AGENTS.md
```

The guide tells the agent how to change your style too, so you can ask it
for "rounded tables" and see them.

Folio also helps agents read long files a part at a time. `folio outline`,
`folio -s "Install" --raw`, `folio grep` and `folio info --json` give the
structure of a document and only the part that the agent needs, with the
line numbers of the file. See [docs/agents.md](docs/agents.md).

## As a Go library

```go
page, err := folio.Render(source,
	folio.WithThemeName("tokyo-night"),
	folio.WithWidth(72),
)
page.WriteTo(os.Stdout)
```

You can draw any part of the page yourself, such as `mermaid` code blocks
as diagrams, and make themes in code. See the [examples](examples), the
[library guide](docs/library.md), and the
[API](https://pkg.go.dev/github.com/ahm3tj4f/folio).

## Build from source

```sh
git clone https://github.com/Ahm3tJ4f/folio.git
cd folio
go run ./cmd/folio README.md
```

The [Taskfile](Taskfile.yaml) has the other jobs: `task test`, `task lint`,
`task assets` draws the pictures of this README again from the real pager,
and `task snapshot` builds the archives of a release with
[GoReleaser](https://goreleaser.com). A tag such as `v0.2.0` makes GitHub
Actions publish a release.

## Credits

Each theme credits the author of its design, and the default theme is
[Flexoki](https://stephango.com/flexoki) by Steph Ango.
Folio reads markdown with [goldmark](https://github.com/yuin/goldmark),
colors code with [Chroma](https://github.com/alecthomas/chroma), and runs
the pager on [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## License

[MIT](LICENSE)
