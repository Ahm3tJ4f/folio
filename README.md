# Folio

Read markdown in the terminal, set like a book.

Folio shows a markdown file as a page: a calm column of text in the middle of
the screen, in the [Flexoki](https://stephango.com/flexoki) colors. It is one
small Go program, built on [Goldmark](https://github.com/yuin/goldmark),
[Glamour](https://github.com/charmbracelet/glamour), and
[Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Features

- A text column in the middle of the screen, 78 cells wide at most.
- Dark and light themes that follow the system.
- A rule after each section heading, hanging indents in lists, and tables in
  the style of booktabs.
- Code on a panel, colored with Chroma, with its language as a caption.
- Search as you type. Case counts only when the query has a capital letter.
- Live reload: the page follows the file while you edit it.
- Open the file in your editor at the line you are reading.

## Installation

```sh
go install github.com/ahm3tj4f/folio/cmd/folio@latest
```

## Usage

```sh
folio README.md       # read a file
folio docs            # read the README of a directory
folio                 # read the README of the working directory
cat notes.md | folio  # read from stdin
folio -p README.md    # print the page instead of opening the pager
```

## Keys

| Key                             | Action                                   |
| ------------------------------- | ---------------------------------------- |
| `j` `k`, `↓` `↑`                | Scroll down, up                          |
| `f` `b`, `pgdn` `pgup`, `space` | Page down, up                            |
| `d` `u`                         | Half page down, up                       |
| `g` `G`, `home` `end`           | Top, bottom                              |
| `/`                             | Search                                   |
| `n` `N`                         | Next match, previous match               |
| `esc`                           | Clear the search                         |
| `e`                             | Edit the file at the line at the top     |
| `c`                             | Copy the markdown                        |
| `r`                             | Reload                                   |
| `t`                             | Switch between the dark and light themes |
| `?`                             | Help                                     |
| `q`                             | Quit                                     |

## Configuration

| Flag            | Environment          | Default | Meaning                           |
| --------------- | -------------------- | ------- | --------------------------------- |
| `-t`, `--theme` | `FOLIO_THEME`        | `auto`  | `auto`, `dark`, or `light`        |
| `-w`, `--width` | `FOLIO_WIDTH`        | `78`    | The widest the text column gets   |
| `-m`, `--mouse` | `FOLIO_ENABLE_MOUSE` | `true`  | Scroll with the mouse wheel       |
| `-p`, `--print` |                      | `false` | Print the page, without the pager |

A flag wins over its environment variable. The `auto` theme follows the
appearance of macOS. On other systems, it follows the background of the
terminal.

Folio writes a log to `folio.log` in the user cache directory, which is
`~/Library/Caches/folio` on macOS.

## How it works

Folio parses the markdown with Goldmark and lays out the page itself, one
block at a time: headings, lists, quotes, tables, code, and rules. Glamour
draws the text inside the blocks, so inline styles, links, and wrapping work
as they do in [Glow](https://github.com/charmbracelet/glow).
