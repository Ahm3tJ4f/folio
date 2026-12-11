## Read markdown with folio

`folio` reads markdown files. When its output is not a terminal, it prints
plain text without colors, and it never opens a pager. Use it to read a
part of a long document, not the whole file.

Read the structure first. Then read only the section that you need:

```sh
folio outline FILE                 # the headings, each with its line number
folio info --json FILE             # title, size, outline, links, code blocks
folio -s "Usage" --raw FILE        # the markdown of one section
folio -L 40:80 --raw FILE          # the markdown of lines 40 to 80
folio links --json FILE            # each link with its line and address
folio code --json FILE             # each code block with its language and lines
folio code -i 2 FILE               # the code of the second code block
folio grep PATTERN FILE            # matching lines, with their sections
```

- `FILE` can be a file, a directory (folio reads its README), an
  `https://` address, or `-` for stdin.
- `--section` (`-s`) takes the text of a heading, its slug (`#usage`), or a
  path such as `"Install > macOS"`. Case is not important. If no heading
  matches, or more than one heading matches, the error shows the near
  headings, and the exit code is 3.
- `--raw` prints the markdown as it is in the file. Without `--raw`, folio
  prints the page as plain text, wrapped to 78 columns, with tables in
  columns. Use `-w` to set the width.
- `--section` and `--lines` work with `outline`, `info`, `links`, `code`,
  and `grep` too. Line numbers are always the line numbers of the whole file,
  so you can use them to edit the file.
- The `--json` output goes to stdout. Errors go to stderr, with an exit
  code that is not zero.
