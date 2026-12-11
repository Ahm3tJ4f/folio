# Folio for coding agents

A coding agent, such as Claude Code, often reads markdown files: READMEs,
design documents, and changelogs. A long file uses much of the context of
the agent. Folio lets the agent read the structure of a file first, and
then only the part that it needs.

## Tell the agent about folio

Add the guide of folio to the instructions of your project:

```sh
folio agents >> AGENTS.md
```

The guide is short. It tells the agent which commands to use. Run
`folio agents` to read it.

## How folio acts in a pipe

When the output of folio is not a terminal, folio:

- Prints plain text, without colors or other escape sequences.
- Never opens the pager, and never waits for keys.
- Wraps the text to 78 columns. Use `-w` to change the width.
- Writes errors to stderr, and data to stdout only.

Thus, an agent can run folio as it runs `cat`.

## The commands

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

## Sections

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

## The JSON output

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
