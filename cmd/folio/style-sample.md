# Style sample

Each part of this page names the keys of the style that change it. Body
text is `text`. *Emphasis* is `emphasis`, **strong text** is `strong`,
~~deleted text~~ is `strikethrough`, and `inline code` is `code`. A
[link](https://example.com) is `link` and `link_url`, a key such as
<kbd>Ctrl</kbd> is `key`, and a footnote[^1] is `footnote`.

## A heading of level 2: h2

The key `heading` changes all the levels. The keys `h1` to `h6` change one.

### A heading of level 3: h3

#### A heading of level 4: h4

> A quote is `blockquote`. Its bar is `blockquote.bar` and
> `blockquote.bar_color`.

> [!NOTE]
> An alert is `alerts.note`, `alerts.tip`, `alerts.important`,
> `alerts.warning`, or `alerts.caution`: a `color`, an `icon`, and a
> `label`.

> [!WARNING]
> This is `alerts.warning`.

- Bullets are `list.bullets`, one for each level.
  - The marks are `list.marker`. The indent is `list.indent`.
    - A third level.
1. Numbers are `list.marker` too.
2. The next number.

- [x] A task that is done: `list.task_done` and `list.done`.
- [ ] A task that is open: `list.task_todo`.

| Part of a table | Keys                                 |
| --------------- | ------------------------------------ |
| The header      | `table.header`                       |
| The lines       | `table.border`, `table.border_color` |
| The width       | `table.expand`                       |

```go
// A code block is code_block, with its caption and line_number.
// The colors of the code are syntax: keyword, string, comment, ...
func Greet(name string) string {
	return "Hello, " + name + "!" // syntax.comment
}
```

Term
: A term of a definition list is `term`.

![A picture is image](picture.png)

---

The break above is `rule`: a `glyph`, and `fill`.

[^1]: The text of a footnote.
