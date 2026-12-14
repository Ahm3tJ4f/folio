// Package tui provides the pager of folio.
package tui

import (
	"fmt"
	"net"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/fsnotify/fsnotify"
)

const statusMessageTimeout = time.Second * 3 // how long to show status messages like "copied markdown"

// NewProgram returns a Bubble Tea program that shows the markdown in the
// pager, and a function to call after the program has run, which stops
// watching the file. It returns an error if the theme of the configuration
// cannot be used.
//
// A nil content starts the pager with no document: it waits for the
// documents that programs send to the viewer.
func NewProgram(cfg Config, content []byte) (*tea.Program, func(), error) {
	log.Debug("Starting folio", "path", cfg.Path, "theme", cfg.Theme, "viewer", cfg.Viewer)

	var listener net.Listener
	if cfg.Viewer != "" {
		var err error
		if listener, err = remote.Listen(cfg.Viewer); err != nil {
			if cfg.MustListen {
				return nil, nil, err //nolint:wrapcheck // the error names the viewer
			}
			log.Info("the pager does not listen", "error", err)
		}
	}

	m, err := newModel(cfg, content, nil)
	if err != nil {
		if listener != nil {
			_ = listener.Close()
		}
		return nil, nil, err
	}
	m.watcher = newWatcher(cfg.Path)
	if cfg.Reload != nil {
		m.settingsWatcher = newSettingsWatcher(cfg.Watch)
	}
	// At 120 frames a second, a frame shows a key or a step of the wheel
	// in 8 ms or less.
	prog := tea.NewProgram(m, tea.WithFPS(120))
	if listener != nil {
		go remote.Serve(listener, func(req remote.Request) remote.Response {
			reply := make(chan remote.Response, 1)
			prog.Send(remoteMsg{req: req, reply: reply})
			select {
			case resp := <-reply:
				return resp
			case <-time.After(remoteTimeout):
				return remote.Response{Error: "the viewer did not answer"}
			}
		})
	}

	cleanup := func() {
		if m.watcher != nil {
			_ = m.watcher.Close()
		}
		if m.settingsWatcher != nil {
			_ = m.settingsWatcher.Close()
		}
		if listener != nil {
			_ = listener.Close()
		}
	}
	return prog, cleanup, nil
}

// remoteTimeout is how long a program that controls the viewer waits for
// an answer.
const remoteTimeout = 5 * time.Second

// state is what the pager is doing.
type state int

const (
	stateBrowse  state = iota // reading the page
	stateSearch               // typing a search
	stateOutline              // choosing a heading to go to
	stateThemes               // choosing a theme
	stateDocs                 // choosing a document
)

// String returns the state in words, for the log.
func (s state) String() string {
	return map[state]string{
		stateBrowse:  "browsing the page",
		stateSearch:  "typing a search",
		stateOutline: "choosing a heading",
		stateThemes:  "choosing a theme",
		stateDocs:    "choosing a document",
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
	docs     []*entry        // the documents
	cur      int             // the document that the reader sees, or -1
	nextID   int             // counts the documents that came without a name
	doc      *folio.Document // the part of the document that the page shows
	page     *folio.Page     // the document, set for the width of the screen
	viewport viewport.Model
	watcher  *fsnotify.Watcher // reports changes to the file, if any

	settingsWatcher *fsnotify.Watcher // reports changes to the settings, if any
	settingPins     bool              // PinHeadings in the settings that were read last
	pins            []pin             // where the headings are on the page

	state      state
	showHelp   bool
	width      int // the width of the screen
	height     int // the height of the screen
	gotoLine   int // the line of the source to show when the next page is set
	gotoOffset int // how far into the lines of that line the view starts

	input   textinput.Model // the search bar, and the filter of a list
	query   string          // the text that the page is searched for
	matches []match         // where the query is on the page
	current int             // the selected match, or -1
	origin  int             // the line of the page in view when a search or a list opened

	sel   selection   // the text that is selected with the mouse
	wheel wheelScroll // turns the events of the wheel into lines

	picker      picker            // the list, when one is open
	headings    []folio.Heading   // the headings in the list of the outline
	themes      []folio.ThemeInfo // the themes in the list of themes
	themeBefore string            // the theme in use when the list of themes opened
	docsBefore  int               // the document in view when the list of documents opened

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

	// The pager scrolls the viewport itself, with the wheel and with the
	// keys.
	vp := viewport.New()
	vp.KeyMap.Left.SetEnabled(false)
	vp.KeyMap.Right.SetEnabled(false)
	vp.MouseWheelEnabled = false

	m := model{
		cfg:      cfg,
		renderer: renderer,
		theme:    cfg.Theme,
		cur:      -1,
		page:     &folio.Page{},
		viewport: vp,
		wheel:    newWheelScroll(cfg.WheelLines),
		watcher:  watcher,
		input:    textinput.New(),
		current:  -1,
		gotoLine: cfg.Line,

		settingPins: cfg.PinHeadings,
	}
	if content != nil {
		id := folio.ThemeID(cfg.Title)
		if id == "" {
			id = "document"
		}
		m.docs = []*entry{{id: id, title: cfg.Title, path: cfg.Path, content: content, part: true, line: 1}}
		m.cur = 0
	}
	m.setStyles()
	m.parse()
	return m, nil
}

// Init starts to watch the file and the settings for changes.
func (m model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if m.watcher != nil {
		cmds = append(cmds, m.waitForChange)
	}
	if m.settingsWatcher != nil {
		cmds = append(cmds, m.waitForSettings)
	}
	return tea.Batch(cmds...)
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
		case stateOutline, stateThemes, stateDocs:
			return m.updatePicker(msg)
		case stateBrowse:
			return m.updateBrowse(msg)
		}

	case fileChangedMsg:
		cmds = append(cmds, m.reload(), m.waitForChange)

	case settingsChangedMsg:
		cmds = append(cmds, m.reloadSettings(), m.waitForSettings)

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

	case remoteMsg:
		resp, cmd := m.handleRemote(msg.req)
		msg.reply <- resp
		cmds = append(cmds, cmd)

	case tea.MouseClickMsg:
		m.mouseDown(msg.Mouse())

	case tea.MouseMotionMsg:
		cmds = append(cmds, m.mouseDrag(msg.Mouse()))

	case tea.MouseReleaseMsg:
		cmds = append(cmds, m.mouseUp(msg.Mouse()))

	case tea.MouseWheelMsg:
		m.scrollWheel(msg.Mouse())

	case selectScrollMsg:
		cmds = append(cmds, m.autoScroll(msg))

	case tea.BlurMsg:
		m.blur()

	case copiedMsg:
		cmds = append(cmds, m.copied(msg))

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
	m.paintBigMatches(rows)
	m.paintSelection(rows)
	m.paintPins(rows, m.pinned())
	parts := []string{strings.Join(rows, "\n")}
	switch {
	case m.picking():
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
		// When the terminal loses the focus, a drag that is not done
		// stops.
		v.ReportFocus = true
	}
	return v
}

// picking reports whether a list is open.
func (m model) picking() bool {
	return m.state == stateOutline || m.state == stateThemes || m.state == stateDocs
}

// showStatusMessage shows a message in the status bar for a few seconds.
func (m *model) showStatusMessage(msg statusMessage) tea.Cmd {
	return m.showStatusFor(msg, statusMessageTimeout)
}

// showStatusFor shows the message in the status bar for the duration.
func (m *model) showStatusFor(msg statusMessage, d time.Duration) tea.Cmd {
	m.statusMessage = msg
	m.statusID++
	id := m.statusID
	return tea.Tick(d, func(time.Time) tea.Msg {
		return statusMessageTimeoutMsg{id}
	})
}

// showError writes the error to the log and shows the message in the
// status bar.
func (m *model) showError(message string, err error) tea.Cmd {
	log.Error(message, "error", err)
	return m.showStatusMessage(statusMessage{message, true})
}
