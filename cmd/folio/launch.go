package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/ahm3tj4f/folio/internal/remote"
)

const (
	launchTimeout = 5 * time.Second // how long to wait for a viewer that was opened
	defaultViewer = "default"
)

// viewerName returns the name of the viewer that this terminal uses: the
// --viewer flag, or $FOLIO_VIEWER, or a name for the window of the
// terminal multiplexer, so that each window has a viewer of its own.
func viewerName() string {
	if viewerFlag != "" {
		return viewerFlag
	}
	if name := os.Getenv("FOLIO_VIEWER"); name != "" {
		return name
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	switch {
	case os.Getenv("REX_BLOCK") != "":
		out, err := exec.CommandContext(ctx, "rex", "whoami", "--json").Output()
		var who struct {
			WindowID string `json:"window_id"`
		}
		if err == nil && json.Unmarshal(out, &who) == nil && who.WindowID != "" {
			return "rex-" + shortID(who.WindowID)
		}
	case os.Getenv("TMUX") != "":
		out, err := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#{session_id}#{window_id}").Output()
		if err == nil && len(strings.TrimSpace(string(out))) > 0 {
			return "tmux-" + strings.Trim(strings.TrimSpace(string(out)), "$@")
		}
	case os.Getenv("ZELLIJ_SESSION_NAME") != "":
		return "zellij-" + os.Getenv("ZELLIJ_SESSION_NAME")
	}
	return defaultViewer
}

// shortID returns the first part of an ID, which is enough to tell the
// windows of one machine apart.
func shortID(id string) string {
	id = strings.TrimPrefix(id, "window:")
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// launchViewer opens a viewer with the name in a new pane of the terminal
// multiplexer, and waits until it listens.
func launchViewer(name string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to find folio: %w", err)
	}
	argv, err := launchCommand(exe, name)
	if err != nil {
		return err
	}

	// The errors go to a file, not to a pipe: a viewer that the command
	// starts in the background keeps a pipe open, and the wait would not
	// end.
	errs, err := os.CreateTemp("", "folio-launch-*.txt")
	if err != nil {
		return fmt.Errorf("unable to open a viewer: %w", err)
	}
	defer os.Remove(errs.Name())              //nolint:errcheck
	defer errs.Close()                        //nolint:errcheck
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec,noctx // the command opens a pane and returns
	cmd.Stderr = errs
	if err := cmd.Run(); err != nil {
		message, _ := os.ReadFile(errs.Name())
		return fmt.Errorf("unable to open a viewer with %s: %w: %s", argv[0], err, strings.TrimSpace(string(message)))
	}

	deadline := time.Now().Add(launchTimeout)
	for time.Now().Before(deadline) {
		if remote.Running(name) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("the viewer that %s opened did not start", argv[0])
}

// launchCommand returns the command that opens a pane with a viewer, for
// the terminal that folio runs in. $FOLIO_LAUNCH can give the command: a
// shell command, in which {} stands for the command of the viewer.
func launchCommand(exe, name string) ([]string, error) {
	viewer := append(viewerEnv(os.Environ()), exe, "viewer", "--viewer", name)
	if custom := os.Getenv("FOLIO_LAUNCH"); custom != "" {
		quoted := make([]string, len(viewer))
		for i, arg := range viewer {
			quoted[i] = shellQuote(arg)
		}
		return []string{"sh", "-c", strings.ReplaceAll(custom, "{}", strings.Join(quoted, " "))}, nil
	}

	switch {
	case os.Getenv("REX_BLOCK") != "":
		return append([]string{"rex", "split", "-b", os.Getenv("REX_BLOCK"), "--focus=false", "--label", "folio", "--"}, viewer...), nil
	case os.Getenv("TMUX") != "":
		return append([]string{"tmux", "split-window", "-h", "-d"}, viewer...), nil
	case os.Getenv("ZELLIJ") != "":
		return append([]string{"zellij", "run", "--direction", "right", "--"}, viewer...), nil
	case os.Getenv("WEZTERM_PANE") != "":
		return append([]string{"wezterm", "cli", "split-pane", "--right", "--"}, viewer...), nil
	case os.Getenv("KITTY_WINDOW_ID") != "":
		return append([]string{"kitten", "@", "launch", "--location=vsplit", "--keep-focus"}, viewer...), nil
	}
	return nil, errors.New("folio cannot open a pane in this terminal: run \"folio viewer\" in a terminal, " +
		"or set FOLIO_LAUNCH to a command that opens one, with {} for the command of the viewer")
}

// viewerEnv returns the start of the command of a viewer that gives it
// the settings of folio in the environment: "env" and the variables, or
// nothing if none is set. A terminal multiplexer starts a pane with its
// own environment, so the viewer would lose them, such as the config
// directory, and the directory of the socket that it must listen on.
func viewerEnv(environ []string) []string {
	var vars []string
	for _, kv := range environ {
		key, _, _ := strings.Cut(kv, "=")
		switch {
		case key == "FOLIO_LAUNCH", key == "FOLIO_VIEWER", strings.HasPrefix(key, "FOLIO_TEST_"):
			// The viewer gets its name as a flag, and opens no pane.
		case strings.HasPrefix(key, "FOLIO_"), key == "XDG_CONFIG_HOME", key == "XDG_RUNTIME_DIR":
			vars = append(vars, kv)
		}
	}
	if len(vars) == 0 {
		return nil
	}
	sort.Strings(vars)
	return append([]string{"env"}, vars...)
}

// shellQuote returns the argument quoted for sh.
func shellQuote(arg string) string {
	if arg != "" && strings.Trim(arg, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:@") == "" {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// sendToViewer sends the request to the viewer, and returns its answer.
// If launch is set and no viewer is open, it opens one first.
func sendToViewer(req remote.Request, launch bool) (remote.Response, error) {
	name := viewerName()
	resp, err := remote.Send(name, req)
	if errors.Is(err, remote.ErrNoViewer) && launch {
		if err = launchViewer(name); err == nil {
			resp, err = remote.Send(name, req)
		}
	}
	if err != nil {
		return resp, err //nolint:wrapcheck // the error of the viewer
	}
	return resp, nil
}
