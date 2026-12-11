// Package tui provides the pager of folio.
package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/fsnotify/fsnotify"
)

const statusMessageTimeout = time.Second * 3 // how long to show status messages like "copied markdown"

// NewProgram returns a Bubble Tea program that shows the markdown in the
// pager, and a function to call after the program has run, which stops
// watching the file. It returns an error if the theme of the configuration
// cannot be used.
func NewProgram(cfg Config, content []byte) (*tea.Program, func(), error) {
	log.Debug("Starting folio", "path", cfg.Path, "theme", cfg.Theme)

	m, err := newModel(cfg, content, nil)
	if err != nil {
		return nil, nil, err
	}
	m.watcher = newWatcher(cfg.Path)
	cleanup := func() {
		if m.watcher != nil {
			_ = m.watcher.Close()
		}
	}
	return tea.NewProgram(m), cleanup, nil
}

// state is what the pager is doing.
type state int

const (
	stateBrowse  state = iota // reading the page
	stateSearch               // typing a search
	stateOutline              // choosing a heading to go to
	stateThemes               // choosing a theme
)

// String returns the state in words, for the log.
func (s state) String() string {
	return map[state]string{
		stateBrowse:  "browsing the page",
		stateSearch:  "typing a search",
		stateOutline: "choosing a heading",
		stateThemes:  "choosing a theme",
	}[s]
}

type (
	// statusMessageTimeoutMsg is sent when the status message with the id
	// has been shown long enough.
	statusMessageTimeoutMsg struct{ id int }

	// statusMessage is a message in the status bar, such as "copied
	// markdown".
	statusMessage struct {
		message string
		isError bool
	}
)

// model is the pager. It shows a document as a page in a column of text in
// the middle of the screen.
type model struct {
	cfg      Config
	renderer *folio.Renderer // sets the page in the theme and for the width of the screen
	theme    string          // the name of the theme
	styles   styles
	content  []byte          // the markdown of the document
	doc      *folio.Document // the part of the document that the page shows
	page     *folio.Page     // the document, set for the width of the screen
	viewport viewport.Model
	watcher  *fsnotify.Watcher // reports changes to the file, if any

	state    state
	showHelp bool
	width    int // the width of the screen
	height   int // the height of the screen
	gotoLine int // the line of the source to show when the first page is set

	input   textinput.Model // the search bar, and the filter of a list
	query   string          // the text that the page is searched for
	matches []match         // where the query is on the page
	current int             // the selected match, or -1
	origin  int             // the line of the page in view when a search or a list opened

	sel *selection // the text that is selected with the mouse, if any

	picker      picker            // the list, when one is open
	headings    []folio.Heading   // the headings in the list of the outline
	themes      []folio.ThemeInfo // the themes in the list of themes
	themeBefore string            // the theme in use when the list of themes opened

	statusMessage statusMessage
	statusID      int // counts status messages, so only the last one times out
}

// newModel returns the pager for the markdown. The page is set when the
// pager learns the size of the screen.
func newModel(cfg Config, content []byte, watcher *fsnotify.Watcher) (model, error) {
	theme, err := cfg.loadTheme(cfg.Theme)
	if err != nil {
		return model{}, err
	}
	opts := append([]folio.Option{}, cfg.Options...)
	opts = append(opts, folio.WithTheme(theme), folio.WithPaper(false))
	renderer, err := folio.New(opts...)
	if err != nil {
		return model{}, fmt.Errorf("unable to use theme %q: %w", cfg.Theme, err)
	}

	vp := viewport.New()
	vp.KeyMap.Left.SetEnabled(false)
	vp.KeyMap.Right.SetEnabled(false)

	m := model{
		cfg:      cfg,
		renderer: renderer,
		theme:    cfg.Theme,
		content:  content,
		page:     &folio.Page{},
		viewport: vp,
		watcher:  watcher,
		input:    textinput.New(),
		current:  -1,
		gotoLine: cfg.Line,
	}
	m.setStyles()
	m.parse()
	return m, nil
}

// Init starts to watch the file for changes, if there is a file.
func (m model) Init() tea.Cmd {
	if m.watcher == nil {
		return nil
	}
	return m.waitForChange
}

// Update handles a message. The methods that change the model run before
// the model is returned: Go does not say whether "return m, m.reload()"
// copies m before or after reload changes it.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cmds = append(cmds, m.setSize(msg.Width, msg.Height))

	case tea.KeyPressMsg:
		switch m.state {
		case stateSearch:
			return m.updateSearch(msg)
		case stateOutline, stateThemes:
			return m.updatePicker(msg)
		case stateBrowse:
			return m.updateBrowse(msg)
		}

	case fileChangedMsg:
		cmds = append(cmds, m.reload(), m.waitForChange)

	case editorFinishedMsg:
		if msg.err != nil {
			log.Error("unable to run editor", "error", msg.err)
			cmds = append(cmds, m.showStatusMessage(statusMessage{"unable to open the editor", true}))
		} else {
			cmds = append(cmds, m.reload())
		}

	case statusMessageTimeoutMsg:
		if msg.id == m.statusID {
			m.statusMessage = statusMessage{}
		}

	case tea.MouseClickMsg:
		m.mouseDown(msg.Mouse())

	case tea.MouseMotionMsg:
		m.mouseDrag(msg.Mouse())

	case tea.MouseReleaseMsg:
		cmds = append(cmds, m.mouseUp())

	default:
		// Other messages, such as the mouse wheel, go to the viewport.
		// While the user types, they go to the input too, such as a paste.
		var cmd tea.Cmd
		top := m.viewport.YOffset()
		m.viewport, cmd = m.viewport.Update(msg)
		m.followViewport(top)
		cmds = append(cmds, cmd)
		if m.state != stateBrowse {
			m.input, cmd = m.input.Update(msg)
			cmds = append(cmds, cmd, m.inputChanged())
		}
	}

	return m, tea.Batch(cmds...)
}

// View returns the page in view, the help or the list if one is open, and
// the status bar, on the paper of the theme.
func (m model) View() tea.View {
	rows := strings.Split(m.viewport.View(), "\n")
	m.paintSelection(rows)
	parts := []string{strings.Join(rows, "\n")}
	switch {
	case m.state == stateOutline || m.state == stateThemes:
		parts = append(parts, m.pickerView())
	case m.showHelp:
		parts = append(parts, m.helpView())
	}
	parts = append(parts, m.statusBarView())

	v := tea.NewView(strings.Join(parts, "\n"))
	v.AltScreen = true
	v.BackgroundColor = m.styles.paper
	v.ForegroundColor = m.styles.text
	if m.cfg.EnableMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// showStatusMessage shows a message in the status bar for a few seconds.
func (m *model) showStatusMessage(msg statusMessage) tea.Cmd {
	m.statusMessage = msg
	m.statusID++
	id := m.statusID
	return tea.Tick(statusMessageTimeout, func(time.Time) tea.Msg {
		return statusMessageTimeoutMsg{id}
	})
}

// showError writes the error to the log and shows the message in the
// status bar.
func (m *model) showError(message string, err error) tea.Cmd {
	log.Error(message, "error", err)
	return m.showStatusMessage(statusMessage{message, true})
}
