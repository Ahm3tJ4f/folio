// The helloworld example renders a short document for the terminal that it
// runs in.
package main

import (
	"fmt"
	"os"

	"github.com/ahm3tj4f/folio"
)

const in = `# Hello World

This is a simple example of **markdown** rendered by folio. See the
[other examples](https://github.com/Ahm3tJ4f/folio/tree/main/examples)
too.

- Headings, lists, and quotes
- Tables and task lists
- Code, in the colors of the theme

Bye!
`

func main() {
	out, err := folio.RenderString(in,
		folio.WithColorProfile(folio.DetectColorProfile(os.Stdout, os.Environ())),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
