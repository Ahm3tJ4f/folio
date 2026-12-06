---
title: Kitchen sink
tags: [a, b]
---

# Kitchen sink :rocket:

Some *emphasis*, **strong**, ~~deleted~~, `code span`, <kbd>Ctrl</kbd>+<kbd>C</kbd>, and a [link](https://example.com "Title").
A footnote[^1] and another[^note]. Auto: https://auto.example.com and <me@example.com>.

> [!NOTE]
> Useful information that users should know.

> [!WARNING]
> Urgent info that needs immediate user attention to avoid problems.
>
> - with a list
> - of two

> [!TIP]
> Short.

## HTML

<p align="center">
  <img src="logo.png" alt="Logo" width="100"><br>
  <b>Centered bold</b> and <a href="https://x.dev">a link</a>
</p>

<details>
<summary>Click to expand</summary>

Hidden *content*.

</details>

<!-- a comment -->

Inline <b>bold</b> and <i>italic</i> and <mark>marked</mark> text&amp;entities &copy; 2025.

## Code

```go
package main

import "fmt"

// main is the entry point.
func main() {
	fmt.Println("hello, 世界") // a very long comment that should wrap around the panel edge when the column is narrow enough
}
```

```
no language
```

```unknownlang
some text
```

## 中文标题

这是一个很长的中文段落，用来测试宽字符的换行是否正确。这是一个很长的中文段落，用来测试宽字符的换行是否正确。

| Feature | Supported | Notes |
|---|:---:|---:|
| Tables | yes | A long cell that needs to wrap when the table is narrow because it has many words |
| `code` | **bold** | [link](https://e.com) |

1. One
   - nested bullet
     - deeper bullet
       - deepest bullet
2. Two
   1. nested number

- [x] done
- [ ] todo

Term
: Definition

***

[^1]: The first footnote.
[^note]: The second footnote, with `code` and more text to wrap around the column edge nicely.
