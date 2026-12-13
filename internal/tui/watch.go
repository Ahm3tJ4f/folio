package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// settingsChangedMsg is sent when a file of the settings has changed and
// the writes have settled.
type settingsChangedMsg struct{}

// newSettingsWatcher returns a watcher for the paths of the settings, or nil
// if there are none or none can be watched. A directory is watched itself,
// and a file through its directory.
func newSettingsWatcher(paths []string) *fsnotify.Watcher {
	if len(paths) == 0 {
		return nil
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Error("unable to create the settings watcher", "error", err)
		return nil
	}
	watched := 0
	for _, path := range paths {
		dir := path
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			dir = filepath.Dir(path)
		}
		if slices.Contains(watcher.WatchList(), dir) {
			continue
		}
		if err := watcher.Add(dir); err != nil {
			log.Info("unable to watch the settings", "dir", dir, "error", err)
			continue
		}
		watched++
	}
	if watched == 0 {
		_ = watcher.Close()
		return nil
	}
	return watcher
}

// isSetting reports whether the file is one of the paths of the settings,
// or a theme file in one of their directories.
func isSetting(paths []string, file string) bool {
	for _, path := range paths {
		if file == path || (filepath.Dir(file) == path && strings.HasSuffix(file, ".json")) {
			return true
		}
	}
	return false
}

// waitForSettings waits until a file of the settings changes, and the
// writes settle.
func (m model) waitForSettings() tea.Msg {
	var settled <-chan time.Time
	for {
		select {
		case event, ok := <-m.settingsWatcher.Events:
			if !ok {
				return nil
			}
			if isSetting(m.cfg.Watch, event.Name) {
				settled = time.After(reloadDelay)
			}
		case err, ok := <-m.settingsWatcher.Errors:
			if !ok {
				return nil
			}
			log.Debug("fsnotify error", "error", err)
		case <-settled:
			return settingsChangedMsg{}
		}
	}
}
