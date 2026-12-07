package tui

import (
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/fsnotify/fsnotify"
)

const reloadDelay = time.Millisecond * 100 // how long writes to the file must settle before a reload

// fileChangedMsg is sent when the file has changed and the writes have
// settled.
type fileChangedMsg struct{}

// newWatcher returns a watcher for the file at the path, or nil if there is
// no file or it cannot be watched. Editors often save a file by putting a
// new file in its place, so the watcher follows the directory.
func newWatcher(path string) *fsnotify.Watcher {
	if path == "" {
		return nil
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Error("unable to create file watcher", "error", err)
		return nil
	}
	dir := filepath.Dir(path)
	if err := watcher.Add(dir); err != nil {
		log.Error("unable to watch directory", "dir", dir, "error", err)
		_ = watcher.Close()
		return nil
	}

	log.Info("fsnotify watching dir", "dir", dir)
	return watcher
}

// waitForChange waits until the file changes. Editors often write a file in
// more than one step, so it waits until the writes settle.
func (m model) waitForChange() tea.Msg {
	var settled <-chan time.Time
	for {
		select {
		case event, ok := <-m.watcher.Events:
			if !ok {
				return nil
			}
			if event.Name == m.cfg.Path && (event.Has(fsnotify.Write) || event.Has(fsnotify.Create)) {
				settled = time.After(reloadDelay)
			}
		case err, ok := <-m.watcher.Errors:
			if !ok {
				return nil
			}
			log.Debug("fsnotify error", "error", err)
		case <-settled:
			return fileChangedMsg{}
		}
	}
}
