# The folio command

This document lists the commands of folio, their flags, and the settings.
Run `folio COMMAND --help` to see the same information in the terminal.

## Read a document

```sh
folio [FILE|DIR|URL|-] [flags]
```

The argument tells folio where the document is:

| Argument      | Document                                                   |
| ------------- | ---------------------------------------------------------- |
| `FILE`        | The markdown file.                                         |
| `DIR`         | The README of the directory.                               |
| `URL`         | The document at an `http://` or `https://` address.        |
| `-`           | The markdown on stdin.                                     |
| No argument   | Stdin, if markdown comes in on a pipe. Else, the README of the working directory. |

Folio looks for a README with these names, in this order: `README.md`,
`README`, `Readme.md`, `Readme`, `readme.md`, `readme`, `README.markdown`,
and `index.md`.

When the output is a terminal, folio opens the pager. When the output is a
pipe or a file, folio prints the page.

In the pager, the name of the file stays at the top of the screen once you
scroll down. Below it, the heading of the section that you read stays, with
the headings of the sections that hold it. Click a pinned
heading to go to it. The key `p` turns pinned headings off and on. To turn
them off for good, run `folio config set pin_headings false`. The theme key
`pager.pinned` sets the color of the band behind them.

### Flags

| Flag                   | Description                                                               |
| ---------------------- | ------------------------------------------------------------------------- |
| `-p`, `--print`        | Print the page. Do not open the pager.                                    |
| `--raw`                | Print the markdown as it is in the file, not the page.                    |
| `-s`, `--section TEXT` | Show only one section. See [Sections](#sections).                         |
| `-L`, `--lines RANGE`  | Show only the lines of the source in the range. See [Lines](#lines).      |
| `-t`, `--theme NAME`   | The theme: a name, the path of a theme file, or `auto`, `dark`, `light`.  |
| `-w`, `--width N`      | The widest that the text column gets, in cells. The least is 20.          |
| `--color WHEN`         | When to use colors: `auto`, `always`, or `never`.                          |
| `--links MODE`         | How to show links: `inline`, `hyperlink`, or `hidden`.                    |
| `-n`, `--line-numbers` | Show the number of each line in code blocks.                              |
| `--paper`              | Print the page on the background color of the theme.                      |
| `-m`, `--mouse`        | Use the mouse in the pager to scroll and to select text. The default is `true`. With `--mouse=false`, the terminal selects text. |
| `--pin-headings`       | Keep the heading of the section that you read at the top of the pager. The default is `true`. |

The flags `--section`, `--lines`, `--theme`, `--width`, and `--color` work
with the other commands too.

With `--color auto`, folio uses colors only when the output is a terminal.
Folio obeys the `NO_COLOR` and `CLICOLOR_FORCE` environment variables.

The link modes have these results:

| Mode        | Result                                                            |
| ----------- | ----------------------------------------------------------------- |
| `inline`    | Folio shows the address after the text of the link.               |
| `hyperlink` | The text is a link that the terminal can open. Not all terminals can. |
| `hidden`    | Folio shows only the text of the link.                            |

### Sections

The value of `--section` selects a heading. The section is the heading and
all the text below it, up to the next heading of the same level or of a
higher level. The value can be:

- The slug of the heading, with or without `#`, such as `#getting-started`.
- The text of the heading, such as `Getting started`. Case is not
  important.
- A path of headings, such as `Install > macOS`. Use a path when more than
  one heading has the same text.
- A part of the text of the heading, if only one heading has it.

If no heading matches, folio names the nearest heading, if one is near.
If more than one heading matches, folio lists them with their paths. In
both cases, the exit code is 3.

### Lines

The value of `--lines` is a range of the lines of the source, counted from
1:

| Range   | Lines                    |
| ------- | ------------------------ |
| `10`    | Line 10.                 |
| `10:20` | Lines 10 to 20.          |
| `10-20` | Lines 10 to 20.          |
| `10:`   | Line 10 to the end.      |
| `:20`   | The start to line 20.    |

Folio shows the blocks that start in the range. With `--section`, folio
uses only the part of the range that is in the section. If no line of the
range is in the section, folio shows an error.

## Describe a document

These commands print information about a document, or find text in it. Each command takes the
same argument as `folio`, and the flags `--section` and `--lines`. With
`--json`, each command prints JSON. See [agents.md](agents.md) for the
form of the JSON.

| Command        | Output                                                                  |
| -------------- | ----------------------------------------------------------------------- |
| `folio outline` | The headings, with their line numbers. `-d N` shows levels 1 to N only. |
| `folio info`   | The title, the size, and the number of headings, links, and code blocks. |
| `folio links`  | The links and images, with their line numbers and addresses.            |
| `folio code`   | The code blocks, with their numbers, lines, and languages.              |
| `folio grep`   | The lines that match a pattern, below the paths of their sections.      |

`folio code -i N` prints the code of the block with the number N, as it
is in the source. `folio code -l LANG` shows only the blocks of the
language.

### Find text

```sh
folio grep PATTERN [FILE|DIR|URL|-]
```

`folio grep` prints the lines of the markdown that match the pattern. It
puts each match below the path of headings of its section, such as
`Guide > Install`. Give the path to `--section` to read the whole section.

The pattern is a regular expression of Go. The search ignores case, unless
the pattern has a capital letter.

| Flag                    | Description                                         |
| ----------------------- | --------------------------------------------------- |
| `-i`, `--ignore-case`   | Ignore case, also when the pattern has a capital letter. |
| `-F`, `--fixed-strings` | Find the pattern as text, not as a regular expression. |
| `--json`                | Print JSON.                                         |

If no line matches, `grep` prints nothing and exits with the code 1.

## The viewer

The viewer is a pager that waits for documents. Programs, such as coding
agents, show documents in it and control it. See [agents.md](agents.md)
for the full workflow.

```sh
folio viewer                     # open a viewer in this terminal
folio show [FILE|URL|-] [flags]  # show a document in the viewer
folio viewer status              # tell what the viewer shows
folio viewer goto SECTION|LINE   # scroll the viewer
folio viewer theme NAME          # change the theme of the viewer
folio viewer close [ID]          # take a document out of the viewer
```

`folio show` reads the markdown from stdin, from `--markdown`, or from a
file or an address. It returns at once, and prints the ID of the document.

| Flag                  | Description                                                     |
| --------------------- | --------------------------------------------------------------- |
| `--markdown TEXT`     | The markdown to show, instead of stdin or a file.               |
| `--title TEXT`        | The title of the document. The default is its first heading.    |
| `--id ID`             | The ID of the document. A document with the same ID is changed. |
| `-a`, `--append`      | Add the markdown to the end of the document with the ID.        |
| `--background`        | Add the document, but keep the view on the current document.   |
| `-s`, `--section`     | Show the document at a section.                                 |
| `-L`, `--lines`       | Show the document at the first line of the range.               |
| `--no-launch`         | If no viewer is open, show an error. Do not open a viewer.      |
| `--viewer NAME`       | The name of the viewer.                                         |
| `--json`              | Print the status of the viewer as JSON.                         |

### Open the viewer

If no viewer is open, `folio show` opens one in a new pane. It finds the
terminal from the environment:

| Terminal | Command that opens the pane                       |
| -------- | ------------------------------------------------- |
| Rex      | `rex split --focus=false`                         |
| tmux     | `tmux split-window -h -d`                         |
| zellij   | `zellij run --direction right`                    |
| WezTerm  | `wezterm cli split-pane --right`                  |
| kitty    | `kitten @ launch --location=vsplit --keep-focus` (it needs remote control) |

In other terminals, open a viewer with `folio viewer`. Or set
`FOLIO_LAUNCH` to a shell command that opens a terminal. In the command,
`{}` stands for the command of the viewer. For example, this command opens
the viewer in a new window of the Terminal app of macOS:

```sh
export FOLIO_LAUNCH='osascript -e "tell app \"Terminal\" to do script \"{}\""'
```

### Names of viewers

Each window of Rex or tmux, and each session of zellij, has a viewer of its
own. In other terminals, the viewer is named `default`. `FOLIO_VIEWER` or
`--viewer` sets another name. A pager that reads a file is a viewer too, if
no other viewer has its name.

A viewer listens on a Unix socket in `$FOLIO_RUNTIME_DIR`. If that is not
set, the socket is in `$XDG_RUNTIME_DIR/folio`, or else in a directory of
the user in the temporary directory. Only the user can open it.

### Keys of the viewer

The viewer has all the keys of the pager, and these keys for documents:

| Key              | Action                                       |
| ---------------- | -------------------------------------------- |
| `tab`            | Next document                                |
| `shift+tab`      | Previous document                            |
| `D`              | List the documents                           |
| `x`              | Close the document, if it came from a program |

## Themes

| Command                          | Result                                                         |
| -------------------------------- | -------------------------------------------------------------- |
| `folio themes`                   | List the themes. `--dark` and `--light` show one appearance.  |
| `folio themes preview [NAME]...` | Show a sample document in each theme. `--all` shows all.      |
| `folio themes show [NAME]`       | Print a theme as JSON. `--short` prints only the changes.     |
| `folio themes new NAME`          | Write a new theme file. `--from NAME` sets the base theme.     |
| `folio themes save NAME [FILE]`  | Check a whole theme in JSON, from a file or stdin, and save it. `--use` uses it. |
| `folio themes check [NAME]...`   | Find problems in themes. Without a name, check your themes and your style. |
| `folio themes reference`         | Print every key of a theme file.                               |
| `folio themes schema`            | Print the JSON schema of theme files.                          |

Without a name, `show` and `preview` use the theme that folio uses now.
`new` writes to the themes directory of the user. See
[themes.md](themes.md).

## Your style

| Command                          | Result                                                         |
| -------------------------------- | -------------------------------------------------------------- |
| `folio style`                    | Print your style as JSON.                                      |
| `folio style set KEY=VALUE...`   | Change keys of your style, such as `h2.color=orange`.          |
| `folio style set JSON`           | Change your style with a JSON merge patch. `-` reads stdin.    |
| `folio style reset [KEY]...`     | Remove keys from your style. Without a key, remove all of it.  |

Your style is a part of a theme that folio lays over every theme. Add
`--sample` to show a sample document in the viewer after a change. See
[themes.md](themes.md#change-all-themes).

## Other commands

| Command             | Result                                                     |
| ------------------- | ---------------------------------------------------------- |
| `folio config`      | Show the settings, the config file, and the themes directory. |
| `folio config init` | Write a config file with the default settings.             |
| `folio config set KEY VALUE` | Change one setting, and keep the rest of the file. |
| `folio agents`      | Print the guide for coding agents.                         |
| `folio completion SHELL` | Print the completion script for `bash`, `zsh`, `fish`, or `powershell`. |

The completion script completes the names of themes and the slugs of
sections too.

## Settings

A setting can come from four places. A later place wins over an earlier
place:

1. The default value.
2. The config file.
3. An environment variable.
4. A flag.

| Config key     | Environment variable | Flag             | Default         |
| -------------- | -------------------- | ---------------- | --------------- |
| `theme`        | `FOLIO_THEME`        | `-t`, `--theme`  | `auto`          |
| `dark_theme`   | `FOLIO_DARK_THEME`   |                  | `flexoki-dark`  |
| `light_theme`  | `FOLIO_LIGHT_THEME`  |                  | `flexoki-light` |
| `width`        | `FOLIO_WIDTH`        | `-w`, `--width`  | `78`            |
| `mouse`        | `FOLIO_ENABLE_MOUSE` | `-m`, `--mouse`  | `true`          |
| `links`        | `FOLIO_LINKS`        | `--links`        | `inline`        |
| `pin_headings` | `FOLIO_PIN_HEADINGS` | `--pin-headings` | `true`          |
| `style`        |                      |                  |                 |

The themes `auto`, `dark`, and `light` refer to `dark_theme` and
`light_theme`. On macOS, `auto` follows the appearance of the system. On
other systems, `auto` follows the background color of the terminal.

The key `style` holds a part of a theme. Folio puts it on top of each
theme. Change it with `folio style set`. This config file shows line
numbers in code blocks for all themes:

```jsonc
{
  "theme": "auto",
  "style": {
    "code_block": { "line_numbers": true }
  }
}
```

`folio config set` changes one setting, and keeps the rest of the config
file with its comments. It checks the new settings first. A pager or a
viewer that is open takes the change at once:

```sh
folio config set theme tokyo-night
folio config set width 90
```

### Files

| File                          | Contents                            |
| ----------------------------- | ----------------------------------- |
| `~/.config/folio/config.json` | The config file. It can have comments. |
| `~/.config/folio/themes/`     | The theme files of the user.        |

If `$FOLIO_CONFIG_DIR` is set, folio uses that directory. Else, if
`$XDG_CONFIG_HOME` is set, folio uses its `folio` directory.

Folio writes a log to `folio.log` in the cache directory of the user. On
macOS, this is `~/Library/Caches/folio`.

## Exit codes

| Code | Meaning                                       |
| ---- | --------------------------------------------- |
| `0`  | Folio did the work.                           |
| `1`  | An error occurred, or `grep` found no match. For `folio show`, no viewer is open and none could be opened. |
| `3`  | The section or the theme was not found, or more than one section matches. |

Errors go to stderr. A script can use the code `3` to try a different
query.
