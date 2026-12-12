## Show documents to the user with folio

`folio` is a markdown viewer in the terminal. When you write something for
the user to read, such as a plan, a report, a long explanation, or a
review, show it in the viewer. Do not write a file for it, and do not
print it in the chat:

```sh
folio show <<'EOF'
# Plan for the cache

## Problem
...
EOF
```

- The viewer opens in a new pane of the terminal, if it is not open. The
  user reads the document there, with search, an outline, and themes.
- `folio show` prints the ID of the document: the slug of its first
  heading, or `--id ID`. Show a document with the same ID again to update
  it. The user stays at the same place in it.
- `folio show --id ID --append` adds markdown to the end of a document.
  Use it to write a long document in parts.
- `folio show -s "Risks" ...` shows the document at a section.
- `folio viewer status --json` tells what the user reads: the document,
  the section, the lines on the screen, and the text that the user
  selected with the mouse. Use it when the user asks about "this part".
- `folio viewer goto SECTION` scrolls the viewer to a section.
- `--background` adds a document without taking the view from the
  document that the user reads.

## Read markdown with folio

When the output of `folio` is not a terminal, it prints plain text, and it
never opens a pager. Use it to read a part of a long document, not the
whole file. Read the structure first, then only the section that you need:

```sh
folio outline FILE                 # the headings, each with its line number
folio info --json FILE             # title, size, outline, links, code blocks
folio -s "Usage" --raw FILE        # the markdown of one section
folio -L 40:80 --raw FILE          # the markdown of lines 40 to 80
folio grep PATTERN FILE            # matching lines, with their sections
folio code -i 2 FILE               # the code of the second code block
```

- `FILE` can be a file, a directory (folio reads its README), an
  `https://` address, or `-` for stdin.
- `--section` (`-s`) takes the text of a heading, its slug (`#usage`), or a
  path such as `"Install > macOS"`. Case is not important. If no heading
  matches, or more than one heading matches, the error shows the near
  headings, and the exit code is 3.
- `--raw` prints the markdown as it is in the file. Without `--raw`, folio
  prints the page as plain text, wrapped to 78 columns.
- Line numbers are always the line numbers of the whole file, so you can
  use them to edit the file.
- The `--json` output goes to stdout. Errors go to stderr, with an exit
  code that is not zero.
