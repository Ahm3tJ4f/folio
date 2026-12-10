package folio

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
)

// DefaultWidth is the width of the text column when no option sets it.
const DefaultWidth = 80

// A LinkMode tells how a page shows the addresses of links.
type LinkMode string

// The link modes.
const (
	// LinksInline shows the address after the text of each link. It is
	// the default, because it works in all terminals and in plain text.
	LinksInline LinkMode = "inline"
	// LinksHyperlink makes the text of each link a hyperlink that the
	// terminal opens, and hides the address. Most modern terminals know
	// hyperlinks; the others show the text only.
	LinksHyperlink LinkMode = "hyperlink"
	// LinksHidden shows the text of each link only.
	LinksHidden LinkMode = "hidden"
)

// An Option configures a [Renderer].
type Option func(*config)

// config holds the configuration of a renderer.
type config struct {
	theme      *Theme
	themeName  string
	width      int
	profile    ColorProfile
	links      LinkMode
	title      string
	tabWidth   int
	margin     int
	paper      bool
	emoji      bool
	extensions []goldmark.Extender
	blocks     map[ast.NodeKind]BlockFunc
	inlines    map[ast.NodeKind]InlineFunc
	code       map[string]CodeFunc

	md goldmark.Markdown // the parser
}

// newConfig returns the default configuration with the options applied.
func newConfig(opts []Option) *config {
	cfg := &config{
		width:    DefaultWidth,
		profile:  TrueColor,
		links:    LinksInline,
		tabWidth: 4,
		emoji:    true,
	}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}

// markdown returns the parser of the configuration. A renderer makes it
// before it is shared, so that goroutines only read it.
func (c *config) markdown() goldmark.Markdown {
	if c.md == nil {
		if len(c.extensions) == 0 && c.emoji {
			c.md = defaultMarkdown()
		} else {
			c.md = newMarkdown(c.extensions, c.emoji)
		}
	}
	return c.md
}

// WithTheme sets the theme of the page. The default is the dark Flexoki
// theme.
func WithTheme(theme *Theme) Option {
	return func(c *config) { c.theme, c.themeName = theme, "" }
}

// WithThemeName sets the theme of the page by its name, such as
// "tokyo-night". See [Themes] for the names. [New] returns an error if no
// theme has the name.
func WithThemeName(name string) Option {
	return func(c *config) { c.theme, c.themeName = nil, name }
}

// WithWidth sets the width of the text column, in cells. No line of the
// page is wider. The default is [DefaultWidth].
func WithWidth(width int) Option {
	return func(c *config) { c.width = width }
}

// WithColorProfile sets the colors that the output can show. The default
// is [TrueColor]. With [NoTTY], the page is plain text without escape
// sequences. Use [DetectColorProfile] to find the profile of a terminal.
func WithColorProfile(profile ColorProfile) Option {
	return func(c *config) { c.profile = profile }
}

// WithLinks tells how the page shows the addresses of links. The default
// is [LinksInline].
func WithLinks(mode LinkMode) Option {
	return func(c *config) { c.links = mode }
}

// WithTitle sets a title to show above the document, such as the name of
// its file. The default is no title.
func WithTitle(title string) Option {
	return func(c *config) { c.title = title }
}

// WithMargin sets the number of blank lines above and below the document.
// The default is 0.
func WithMargin(lines int) Option {
	return func(c *config) { c.margin = lines }
}

// WithPaper tells if the page has the paper of the theme as its
// background. Each line is then filled to the width of the column. The
// default is false: the page has the background of the terminal.
func WithPaper(enabled bool) Option {
	return func(c *config) { c.paper = enabled }
}

// WithTabWidth sets the distance between tab stops in code, in cells. The
// default is 4.
func WithTabWidth(width int) Option {
	return func(c *config) { c.tabWidth = width }
}

// WithEmoji tells if emoji names such as :rocket: become emoji. The
// default is true.
func WithEmoji(enabled bool) Option {
	return func(c *config) { c.emoji = enabled }
}

// WithExtensions adds extensions to the markdown parser. Folio draws the
// nodes that it does not know as their text. To draw the nodes of an
// extension in another way, add [WithBlock] or [WithInline].
func WithExtensions(extensions ...goldmark.Extender) Option {
	return func(c *config) { c.extensions = append(c.extensions, extensions...) }
}

// WithBlock sets the function that draws the block nodes of a kind. It can
// draw the nodes of an extension, or draw a standard block in a new way.
// If the function returns false, folio draws the block in the usual way.
func WithBlock(kind ast.NodeKind, fn BlockFunc) Option {
	return func(c *config) {
		if c.blocks == nil {
			c.blocks = map[ast.NodeKind]BlockFunc{}
		}
		c.blocks[kind] = fn
	}
}

// WithInline sets the function that draws the inline nodes of a kind, such
// as [ast.KindEmphasis] or the kind of a node of an extension. If the
// function returns nil, folio draws the node in the usual way.
func WithInline(kind ast.NodeKind, fn InlineFunc) Option {
	return func(c *config) {
		if c.inlines == nil {
			c.inlines = map[ast.NodeKind]InlineFunc{}
		}
		c.inlines[kind] = fn
	}
}

// WithCodeBlock sets the function that draws the code blocks of a
// language, such as "mermaid". The language "*" is for all code blocks. If
// the function returns false, folio draws the block in the usual way.
func WithCodeBlock(language string, fn CodeFunc) Option {
	return func(c *config) {
		if c.code == nil {
			c.code = map[string]CodeFunc{}
		}
		c.code[strings.ToLower(language)] = fn
	}
}
