Read markdown in the terminal, *set like a book*. A theme gives the page
its colors: **strong text**, `inline code`, ~~deleted text~~, a
[link](https://example.com), and a key such as <kbd>Ctrl</kbd>.

## Sections

> [!TIP]
> Press <kbd>T</kbd> in the pager to try the themes on your own document.

> A quote steps back from the text around it, so that the reader knows
> that someone else speaks.

```go
// Greet returns a greeting for the name.
func Greet(name string) (string, error) {
	if name == "" {
		return "", errors.New("no name")
	}
	return fmt.Sprintf("Hello, %s! (%d)", name, 42), nil
}
```

### Lists and tables

1. A numbered item
   - with a bullet below it
2. Another numbered item

- [x] A task that is done
- [ ] A task that is open

| Theme        | Appearance | Colors |
| ------------ | ---------- | -----: |
| Flexoki Dark | dark       |     17 |
| One Light    | light      |     17 |

> [!WARNING]
> A warning looks like this.
