package watch

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounce = 100 * time.Millisecond

type Watcher struct {
	fw       *fsnotify.Watcher
	onChange func()
	logf     func(format string, args ...any)
}

func New(root string, onChange func(), logf func(format string, args ...any)) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{fw: fw, onChange: onChange, logf: logf}
	if err := w.addRecursive(root); err != nil {
		_ = fw.Close()
		return nil, err
	}
	return w, nil
}

func (w *Watcher) addRecursive(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		base := filepath.Base(path)
		if d.IsDir() {
			if path != root && (strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_")) {
				return filepath.SkipDir
			}
			if err := w.fw.Add(path); err != nil {
				w.logf("watch: cannot watch %s: %v", path, err)
			}
		}
		return nil
	})
}

// Run blocks until ctx is done. Events are coalesced by a 100ms debounce
// timer so a burst of writes triggers a single onChange call.
func (w *Watcher) Run(ctx context.Context) {
	defer func() { _ = w.fw.Close() }()
	timer := time.NewTimer(debounce)
	if !timer.Stop() {
		<-timer.C
	}

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-w.fw.Events:
			if !ok {
				return
			}
			if w.handleEvent(ev) {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(debounce)
			}
		case <-timer.C:
			w.onChange()
		case _, ok := <-w.fw.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) handleEvent(ev fsnotify.Event) bool {
	if ev.Op.Has(fsnotify.Chmod) && !ev.Op.Has(fsnotify.Create) {
		return false
	}
	if ev.Op.Has(fsnotify.Create) && isDir(ev.Name) {
		_ = w.addRecursive(ev.Name)
	}
	return w.relevant(ev)
}

func (w *Watcher) relevant(ev fsnotify.Event) bool {
	if isDir(ev.Name) {
		return true
	}
	ext := strings.ToLower(filepath.Ext(ev.Name))
	return ext == ".md" || ext == ".markdown"
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}
