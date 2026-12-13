# Folio for coding agents

Folio is made to be controlled by coding agents, such as Claude Code. The
agent does the work with the command line. The user reads in the viewer.

Folio helps an agent in three ways:

- **It shows documents to the user.** An agent writes a plan, a report, or
  a long explanation as markdown, and folio shows it in a viewer in the
  terminal. No file is necessary. The user reads it with good typography,
  an outline, search, and themes. The agent can update the document, move
  the view, and read what the user selects.
- **It reads documents for the agent.** A long markdown file uses much of
  the context of an agent. Folio gives the structure of a file first, and
  then only the part that the agent needs.
- **It lets the agent change how folio looks.** The user says what they
  like, such as "orange headings and rounded tables", and the agent sets it.
  Folio checks each change, saves it in the settings of the user, and shows
  it at once.

## Tell the agent about folio

Add the guide of folio to the instructions of your project:

```sh
folio agents >> AGENTS.md
```

The guide is short. It tells the agent which commands to use. Run
`folio agents` to read it.

If the agent speaks the Model Context Protocol, you can give it the tools
of folio as an MCP server too. For Claude Code:

```sh
claude mcp add folio -- folio mcp
```

## Show documents to the user

The agent sends markdown to `folio show` on stdin:

```sh
folio show <<'EOF'
# Plan for the cache

## Problem

The cache keeps entries after they expire.
EOF
```

`folio show` returns at once, and prints the ID of the document. The
document shows in the viewer of the terminal. If the viewer is not open,
`folio show` opens it in a new pane. It can do this in Rex, tmux, zellij,
WezTerm, and kitty. In other terminals, the user opens a viewer with
`folio viewer`, or sets `FOLIO_LAUNCH` (see [cli.md](cli.md#the-viewer)).

### Documents and IDs

The viewer keeps each document that it gets. The user goes from one to the
next with `tab`, and lists them with `D`.

Each document has an ID. The ID is the value of `--id`, or else the slug
of the title, or else the slug of the first heading. Thus, `# Plan for the
cache` gets the ID `plan-for-the-cache`.

| Command                                  | Result                                                   |
| ---------------------------------------- | -------------------------------------------------------- |
| `folio show FILE`                        | Show a file. Markdown on stdin needs no file.            |
| `folio show --markdown "# Hi"`           | Show the markdown of the flag.                           |
| `folio show --id plan ...`               | Show the document with the ID `plan`. If the viewer has it, change it. |
| `folio show --id plan --append ...`      | Add the markdown to the end of the document `plan`.      |
| `folio show --background ...`            | Add the document, but keep the view on the current document. |
| `folio show -s "Risks" ...`              | Show the document at a section.                          |
| `folio viewer goto "Risks"`              | Scroll the viewer to a section, or to a line.            |
| `folio viewer theme gruvbox-light`       | Change the theme of the viewer.                          |
| `folio viewer close plan`                | Take the document `plan` out of the viewer.              |
| `folio viewer status --json`             | Tell what the user reads.                                |

When a document changes, the user stays at the same place in it. When an
agent adds to the end of the document and the user reads the end, the view
follows the new text. Thus, an agent can write a long document in parts,
and the user can read it while the agent writes.

### What the user reads

`folio viewer status --json` tells what the viewer shows:

```json
{
  "ok": true,
  "id": "plan-for-the-cache",
  "status": {
    "theme": "flexoki-dark",
    "documents": [
      {"id": "plan-for-the-cache", "title": "Plan for the cache", "lines": 42, "current": true}
    ],
    "view": {
      "id": "plan-for-the-cache",
      "first_line": 12,
      "last_line": 38,
      "section": ["Plan for the cache", "Problem"],
      "slug": "problem",
      "percent": 40,
      "selection": "The cache keeps entries after they expire."
    }
  }
}
```

`selection` is the text that the user selected with the mouse. When the
user asks about "this part", the agent can read the selection, or the
section on the screen.

### One viewer for each window

Each window of Rex, tmux, or zellij has a viewer of its own. Thus, an agent
shows its documents in the window where it runs. In other terminals, there
is one viewer, named `default`. Set `FOLIO_VIEWER` or `--viewer` to use
another name.

A pager that reads a file, such as `folio README.md`, is a viewer too, if
no other viewer has its name.

### The MCP server

The command line is the interface of folio. An agent that can run
commands, such as Claude Code, needs nothing else.

`folio mcp` gives the same functions as tools of the Model Context
Protocol, for agents that cannot run commands, such as a chat app on the
desktop. Each tool does what a command does, with the same code:

| Tool              | Command                                     |
| ----------------- | ------------------------------------------- |
| `show_document`   | `folio show`                                |
| `viewer_status`   | `folio viewer status --json`                |
| `goto`            | `folio viewer goto`                         |
| `set_theme`       | `folio viewer theme`, and with `save`, `folio config set theme` |
| `list_themes`     | `folio themes --json`                       |
| `close_document`  | `folio viewer close`                        |
| `get_style`       | `folio style`, and `folio config --json`    |
| `set_style`       | `folio style set`                           |
| `reset_style`     | `folio style reset`                         |
| `style_reference` | `folio themes reference`                    |
| `save_theme`      | `folio themes save --use`                   |

## Change how folio looks

Each user likes a different page. Folio lets an agent make the page
personal, with the words of the user. For example, the user says "make the
section headings orange, with a line below, and use arrows as bullets".
The agent runs:

```sh
folio style set h2.color=orange h2.rule=below 'list.bullets=["▸","–"]'
```

### The style

The style is a part of a theme that folio lays over every theme. It is in
the config file of the user, below the key `style`. It has the keys of a
theme file, so it can change any part of the page:

| To change                       | Keys                                                      |
| ------------------------------- | --------------------------------------------------------- |
| The colors of all elements      | `palette.accent`, `palette.text`, `palette.muted`, ...    |
| Headings                        | `heading`, `h1` to `h6`: `color`, `prefix`, `uppercase`, `align`, `rule` |
| Lists and tasks                 | `list.bullets`, `list.indent`, `list.task_done`, `list.task_todo` |
| Quotes and alerts               | `blockquote.bar`, `blockquote.italic`, `alerts.note.icon`, ... |
| Tables                          | `table.border`, `table.header`, `table.expand`            |
| Code                            | `code_block.line_numbers`, `code_block.wrap`, `code`, `syntax.keyword` |
| Links, rules, and the pager     | `link`, `link_url`, `rule.glyph`, `pager.match`, ...      |
| Margins, spacing, and justified text | `layout.align`, `layout.margin`, `layout.paragraph_spacing`, `layout.paragraph_indent`, `layout.justify`, `h2.space_after` |
| The width of the column         | The setting `width`: `folio config set width 70`          |

`folio themes reference` prints every key, with the values that it takes.

| Command                                   | Result                                            |
| ----------------------------------------- | ------------------------------------------------- |
| `folio style`                             | Print the style as JSON.                          |
| `folio style set KEY=VALUE...`            | Change keys. A value is JSON if it can be, or text. |
| `folio style set '{"h2": {...}}'`         | Change keys with a JSON merge patch. `-` reads stdin. |
| `folio style reset KEY...`                | Remove keys. Without a key, remove the whole style. |
| `folio style set ... --sample`            | Also show a sample document in the viewer.        |
| `folio config set KEY VALUE`              | Change `theme`, `dark_theme`, `light_theme`, `width`, `mouse`, or `links`. |
| `folio themes new NAME --from THEME`      | Start a theme of the user's own.                  |
| `folio themes save NAME --use`            | Save a whole theme in JSON from stdin, and use it. |
| `folio themes check`                      | Find problems in the themes of the user and in the style. |

### Safe changes

Folio checks a change with each theme of the settings before it saves it.
If a key or a value is wrong, folio saves nothing. The error tells which
key is wrong, and the key that is most like it:

```text
$ folio style set h2.colr=orange
folio: unable to use the style: h2.colr: unknown key. Did you mean "color"?
```

Folio keeps the rest of the config file as it is, with its comments.

### At once

The pager and the viewer watch the config file and the themes directory. A
change shows on the page that is open, at the same place in the document.
Thus, the user and the agent can work on the look together: the user says
what to change, and sees it while the agent changes it.

## Read documents

### How folio acts in a pipe

When the output of folio is not a terminal, folio:

- Prints plain text, without colors or other escape sequences.
- Never opens the pager, and never waits for keys.
- Wraps the text to 78 columns. Use `-w` to change the width.
- Writes errors to stderr, and data to stdout only.

Thus, an agent can run folio as it runs `cat`.

### The commands

| Command                       | Output                                              |
| ----------------------------- | --------------------------------------------------- |
| `folio outline FILE`          | The headings, each with its line number.            |
| `folio info FILE`             | The title, the size, and the number of parts.        |
| `folio -s QUERY FILE`         | One section, as plain text.                          |
| `folio -s QUERY --raw FILE`   | One section, as markdown.                            |
| `folio -L 40:80 --raw FILE`   | Lines 40 to 80, as markdown.                         |
| `folio links FILE`            | The links, each with its line number.                |
| `folio code FILE`             | The code blocks, each with its number and lines.     |
| `folio code -i N FILE`        | The code of block `N`, as it is in the file.         |
| `folio grep PATTERN FILE`     | The lines that match, below the paths of their sections. |

`FILE` can be a file, a directory (folio reads its README), an `https://`
address, or `-` for stdin. Add `--json` to `outline`, `info`, `links`,
`code`, and `grep` to get JSON.

The flags `--section` and `--lines` work with all these commands. For
example, `folio code -s install FILE` lists only the code blocks of the
section "Install".

Line numbers are always the line numbers of the whole file, also in a
section. Thus, an agent can read a section and then edit the file at the
right line.

### Sections

The query of `--section` (`-s`) can be:

- The slug of a heading: `#getting-started`.
- The text of a heading: `"Getting started"`. Case is not important.
- A path of headings: `"Install > macOS"`.
- A part of the text of one heading only: `getting`.

If no heading matches, folio names the nearest heading, if one is near.
It exits with the code 3:

```text
$ folio -s instl README.md
folio: section not found: "instl". Did you mean "Installation"?
```

If more than one heading matches, folio lists them with their lines and
paths. It exits with the code 3.

### The JSON output

`folio outline --json` prints a list of headings:

```json
[
  {
    "level": 2,
    "text": "Install",
    "slug": "install",
    "line": 22,
    "end_line": 27,
    "path": ["Folio", "Install"]
  }
]
```

The section of a heading goes from `line` to `end_line`.

`folio links --json` prints a list of links:

```json
[
  {"kind": "link", "text": "Glow", "url": "https://github.com/charmbracelet/glow", "line": 9}
]
```

The `kind` is `link`, `image`, or `autolink`. A link can have a `title`.

`folio code --json` prints a list of code blocks:

```json
[
  {"language": "sh", "info": "sh", "code": "go install ./cmd/folio\n", "line": 42, "end_line": 44}
]
```

`line` and `end_line` are the lines of the fences.

`folio grep --json` prints a list of the lines that match:

```json
[
  {"line": 43, "text": "go install github.com/ahm3tj4f/folio/cmd/folio@latest", "section": ["Folio", "Installation"], "slug": "installation"}
]
```

`section` is the path of headings of the section that holds the line. Give
the `slug` to `--section` to read the whole section. If no line matches,
`grep` prints nothing and exits with the code 1, as the grep command does.
With `--json`, it prints `[]` and exits with the code 0.

`folio info --json` prints one object with all of these:

| Key            | Value                                                     |
| -------------- | --------------------------------------------------------- |
| `title`        | The title in the front matter, or the first heading of level 1. |
| `front_matter` | The YAML or TOML front matter, if the file has it.        |
| `stats`        | `lines`, `words`, and `reading_minutes`.                  |
| `outline`      | The headings, as `folio outline --json` prints them.      |
| `links`        | The links, as `folio links --json` prints them.           |
| `code_blocks`  | The code blocks, as `folio code --json` prints them.      |

## Exit codes

| Code | Meaning                                  |
| ---- | ---------------------------------------- |
| `0`  | Folio did the work.                      |
| `1`  | An error occurred, and stderr tells why. Or `grep` found no match. |
| `3`  | The section or the theme was not found, or more than one section matches. |
