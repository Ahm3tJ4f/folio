// Package themes holds the theme files that are built into folio.
//
// Each file is a theme in the JSON format of folio, as ParseTheme reads it.
// index.json lists the themes, with their names, appearances, and authors,
// so that folio can list them without reading each file.
package themes

import "embed"

// FS holds the theme files and index.json.
//
//go:embed *.json
var FS embed.FS
