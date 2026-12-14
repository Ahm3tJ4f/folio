# Themes

A theme tells how a page looks: its colors, and the marks that folio draws
around the text, such as bullets and rules. This guide tells how to use
the themes of folio and how to make a theme.

## Use a theme

Run `folio themes` to list the themes. Each line shows the colors of the
theme on its paper. The mark `›` shows the theme that folio uses now.

```sh
folio themes                  # all the themes
folio themes --light          # the light themes only
folio themes preview one-dark # a sample document in a theme
```

To read a document in a theme, give the name of the theme to `--theme`:

```sh
folio -t catppuccin-latte README.md
```

To keep a theme, set it in the config file or in the environment:

```sh
export FOLIO_THEME=gruvbox-dark
```

The theme `auto` is the default. It uses `dark_theme` when the system is
dark, and `light_theme` when the system is light. In the pager, press `t`
to switch between these two themes. Press `T` to choose a theme from the
list. The page shows each theme while you move through the list.

## The three layers of a theme

A theme has three layers:

1. **The palette** gives names to 17 colors, such as `paper`, `text`,
   `accent`, and `red`.
2. **The styles** tell how each part of a page looks: the headings, the
   quotes, the tables, the code blocks, and the pager. A style usually
   refers to a color of the palette by its name.
3. **The syntax styles** tell how code looks in code blocks.

Because the styles refer to the palette, a change to one color of the
palette changes all the parts that use it. Thus, a new theme often needs
only a new palette.

The key `layout` sets how the text sits on the screen. See
[The layout](#the-layout).

### The palette

| Name        | Use                                                            |
| ----------- | -------------------------------------------------------------- |
| `paper`     | The background of the page.                                    |
| `panel`     | The background of code.                                        |
| `highlight` | The background of search matches and of the selected item in a list. |
| `text`      | Body text.                                                     |
| `strong`    | Text that stands out: strong text, the title, and the top heading. |
| `muted`     | Text that steps back: quotes, captions, and the status line.   |
| `faint`     | The quietest text: rules, link addresses, and deleted text.    |
| `accent`    | The main accent color: section headings and list markers.      |
| `link`      | The text of links.                                             |
| `red`, `orange`, `yellow`, `green`, `cyan`, `blue`, `purple`, `magenta` | The hues of the theme. |

A color of the palette can refer to another color of the palette. For
example, `"link": "blue"` makes links blue.

### Colors

A color can be:

- A name of the palette, such as `accent`.
- A hex color, such as `#FF9E64`. A hex color with alpha, such as
  `#FF9E6480`, is mixed with the paper.
- An ANSI color number from `0` to `255`. The terminal sets the value of
  the colors `0` to `15`, so these colors follow the theme of the terminal.
- An empty string, for the default color of the terminal.

Folio changes each color to the colors that the terminal can show. A
terminal with 256 colors gets the nearest of the 256 colors.

### The layout

The key `layout` sets the place of the text on the screen, and the space
around it and in it:

| Key                 | Value              | Default  | Result                                              |
| ------------------- | ------------------ | -------- | --------------------------------------------------- |
| `align`             | `center` or `left` | `center` | Where the column of text is on a wide screen.       |
| `margin`            | 0 to 40            | 3        | The least space beside the column, in cells.         |
| `margin_top`        | 0 to 20            | 0        | Blank lines above the page.                          |
| `margin_bottom`     | 0 to 20            | 0        | Blank lines below the page.                          |
| `block_spacing`     | 0 to 8             | 1        | Blank lines between blocks, and between the items of a loose list. |
| `paragraph_spacing` | 0 to 8             | 1        | Blank lines between two paragraphs.                  |
| `paragraph_indent`  | 0 to 16            | 0        | The indent of the first line of a paragraph that follows a paragraph. |
| `justify`           | `true` or `false`  | `false`  | Stretch the lines of paragraphs to both edges.       |

Each heading has `space_before` and `space_after` too: the blank lines
above and below it. The width of the column is not a part of the theme.
It is the setting `width`: `folio config set width 70`.

### Big headings

A terminal shows all its text in one size. To make a heading bigger than
the text, folio draws its letters with blocks. The key `size` of a heading
sets this:

| Value    | Result                                     |
| -------- | ------------------------------------------ |
| `normal` | The size of the text. This is the default. |
| `large`  | Capital letters, 3 lines high.             |
| `huge`   | Letters, 4 lines high.                     |

Flexoki, the default theme, has a `huge` title (`h1`) and `large` headings
of level 2 (`h2`). The other themes keep the normal size. To use normal
headings in Flexoki, or big headings in all themes, change your style:

```sh
folio style set h1.size=normal h2.size=normal   # normal headings
folio style set h1.size=huge h2.size=large      # big headings in all themes
```

Some headings stay at the normal size:

- A heading that is in a quote or a list.
- A heading with a letter that the big letters do not have, such as `é` or
  a Chinese letter. Emoji are left out of the big letters.
- A heading with a word that is wider than the column.
- All headings, when the output is not a terminal. Thus, programs and
  agents always get words.

In the pager, a search finds the words of big headings, and a selection
copies their words. A pinned heading shows at the normal size.

This layout sets a page like the page of a book:

```jsonc
{
  "layout": { "justify": true, "paragraph_indent": 3, "paragraph_spacing": 0 }
}
```

A justified line never gets spaces wider than three cells. A line that
needs more, such as a short line before a long address, keeps its length.
The spaces in code keep their width too.

## Make a theme

A theme file is a JSON file. It can have comments and a comma after the
last item. Put theme files in `~/.config/folio/themes`. Folio finds the
themes in this directory by the names in the files.

To start a theme, run this command:

```sh
folio themes new "Night Shift" --from tokyo-night
```

The command writes `~/.config/folio/themes/night-shift.json`:

```jsonc
{
  "$schema": "https://raw.githubusercontent.com/ahm3tj4f/folio/main/docs/schema/theme.schema.json",
  "name": "Night Shift",
  "appearance": "dark",
  "extends": "tokyo-night",

  // The palette gives names to the colors of the theme. Change a color
  // here, and each part of the page that uses it follows.
  "palette": {
    "accent": "#7DCFFF"
  }
}
```

The key `$schema` lets an editor, such as VS Code, complete and check the
keys of the file.

### Extends

The key `extends` names the theme that the file starts from. The file then
sets only what is different. When the base theme changes, the theme
follows it. A theme can extend a built-in theme, or another theme file.

Without `extends`, a theme starts from the standard look of folio. The
standard look has the layout of the Flexoki themes, and its styles refer
to the palette only. Thus, a theme without `extends` must set the whole
palette.

### Merge rules

Folio merges a theme file into its base theme one key at a time:

- A key that the file does not have keeps the value of the base.
- An object in the file changes only the keys that it has. Thus,
  `"h2": {"color": "blue"}` changes the color of `h2` and keeps its rule.
- `null` removes the value of the base. For example, `"code": null` removes
  the style of inline code.
- The key `heading` sets the keys of all the heading levels at one time.
  The keys `h1` to `h6` then set what is different for one level.

These are the rules of a JSON merge patch
([RFC 7396](https://www.rfc-editor.org/rfc/rfc7396)).

### Examples

Show all headings in capital letters, with a rule below each one:

```jsonc
{
  "name": "Caps",
  "extends": "flexoki-light",
  "heading": { "uppercase": true, "rule": "below" }
}
```

Draw tables with rounded borders, and show line numbers in code blocks:

```jsonc
{
  "name": "Boxes",
  "extends": "one-dark",
  "table": { "border": "rounded", "border_color": "faint" },
  "code_block": { "line_numbers": true }
}
```

Use the 16 colors of the terminal, so the page follows the theme of the
terminal:

```jsonc
{
  "name": "Terminal",
  "extends": "flexoki-dark",
  "palette": {
    "paper": "", "panel": "0", "highlight": "8",
    "text": "", "strong": "15", "muted": "7", "faint": "8",
    "accent": "4", "link": "6",
    "red": "1", "orange": "9", "yellow": "3", "green": "2",
    "cyan": "6", "blue": "4", "purple": "5", "magenta": "13"
  }
}
```

Change the marks of lists and of breaks:

```jsonc
{
  "name": "Marks",
  "extends": "gruvbox-dark",
  "list": { "bullets": ["–", "·"], "task_done": "☑", "task_todo": "☐" },
  "rule": { "glyph": "─", "fill": true }
}
```

To see all the keys of a theme with their values, run
`folio themes show NAME`. To see the keys with their descriptions, read
[theme-reference.md](theme-reference.md).

### Change all themes

The key `style` of the config file holds a part of a theme. Folio puts it
on top of each theme that it uses. Use it to make folio your own, in any
theme. `folio style set` changes it, one key or many keys at a time:

```sh
folio style set h2.color=orange h2.rule=below table.border=grid
folio style set 'list.bullets=["▸","–"]' heading.uppercase=true
folio style                 # print the style
folio style reset h2.rule   # remove a key, or all keys without a name
```

The command writes the config file for you:

```jsonc
// ~/.config/folio/config.json
{
  "style": {
    "h2": { "color": "orange", "rule": "below" },
    "table": { "border": "grid" }
  }
}
```

Folio checks the style with each theme of the settings before it writes
it, and keeps the rest of the file as it is, with its comments. A pager or
a viewer that is open shows each change at once. Add `--sample` to show a
sample document in the viewer, with an element of each kind.

A coding agent can do all this for you: tell it what you like. See
[agents.md](agents.md#change-how-folio-looks).

### Errors

Folio checks a theme when it reads the file. An error gives the path of
the key, and a hint if a key has a typing error:

```text
folio: /home/me/.config/folio/themes/night-shift.json: h2.colour: unknown key. Did you mean "color"?
```

If a file in the themes directory has an error, folio shows a warning and
uses the other themes. `folio themes check` finds the problems of all your
themes and of the style at one time.

`folio themes reference` prints every key of a theme file. It is the same
as the [theme reference](theme-reference.md).

## The built-in themes

Each built-in theme names the author of its design and where the design
comes from. Run `folio themes --json` to get the list with these fields.

| Family           | Themes                                                                 |
| ---------------- | ---------------------------------------------------------------------- |
| Flexoki          | `flexoki-dark`, `flexoki-light`                                        |
| Ayu              | `ayu-dark`, `ayu-mirage`, `ayu-light`, and the Ayu Glass themes        |
| Catppuccin       | `catppuccin-mocha`, `-macchiato`, `-frappe`, `-latte`, and more        |
| Dracula          | `dracula`, `dracula-light-alucard`                                     |
| GitHub           | `github-dark`, `github-light`, and the dimmed, high-contrast, colorblind, and tritanopia themes |
| Gruvbox          | `gruvbox-dark`, `gruvbox-light`, each with a hard and a soft form      |
| JetBrains        | `jetbrains-dark`, `jetbrains-islands-dark`, `jetbrains-light`          |
| macOS Classic    | `macos-classic-dark`, `macos-classic-light`                            |
| Nightfox         | `nightfox`, `dayfox`, `dawnfox`, `duskfox`, `nordfox`, `terafox`, `carbonfox` |
| One              | `one-dark`, `one-light`, `one-dark-pro`                                |
| Snazzy           | `snazzy-theme`                                                         |
| The Dark Side    | `the-dark-side`                                                        |
| Tokyo Night      | `tokyo-night`, `tokyo-night-storm`, `tokyo-night-moon`, `tokyo-night-light` |
| VS Code          | `vscode-dark-modern`                                                   |
| Zedokai          | `zedokai`, `zedokai-light`, and their filter forms                     |

### Make the built-in themes again

The built-in themes are made from theme family files: JSON files with a
list of themes, each with the colors of an editor and of its syntax. Some
families have forms that differ only in how much of the desktop shows
through the window, such as "Catppuccin Mocha (Blur)". A terminal page has
no window of its own, so only one form stays:

- If two themes have the same name without marks such as "(Blur)", the
  theme with an opaque window stays.
- If two themes look the same, the theme with the shorter name stays.

```sh
task themes -- DIR:DIR...
```
