package jsonstore

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// WatchEvent is an external change to a file under the watched directory.
type WatchEvent struct {
	Kind string // add | change | unlink
	File string
}

var ignored = regexp.MustCompile(`(^|[\\/])\.[^\\/]*\.tmp$|\.corrupt-\d+$|\.bak$`)

// Watcher recursively watches a directory, coalescing bursts per file (like chokidar's awaitWriteFinish).
type Watcher struct {
	w      *fsnotify.Watcher
	done   chan struct{}
	mu     sync.Mutex
	timers map[string]*time.Timer
	known  map[string]bool
}

// WatchDir starts watching dir; onEvent runs on a background goroutine.
func WatchDir(dir string, onEvent func(WatchEvent)) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{w: fw, done: make(chan struct{}), timers: map[string]*time.Timer{}, known: map[string]bool{}}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			if d.IsDir() {
				_ = fw.Add(p)
			} else {
				w.known[p] = true
			}
		}
		return nil
	})
	go w.loop(onEvent)
	return w, nil
}

func (w *Watcher) loop(onEvent func(WatchEvent)) {
	for {
		select {
		case <-w.done:
			return
		case ev, ok := <-w.w.Events:
			if !ok {
				return
			}
			if ignored.MatchString(ev.Name) {
				continue
			}
			if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
				if ev.Op&fsnotify.Create != 0 {
					_ = w.w.Add(ev.Name)
				}
				continue
			}
			file := ev.Name
			w.mu.Lock()
			if t := w.timers[file]; t != nil {
				t.Stop()
			}
			w.timers[file] = time.AfterFunc(100*time.Millisecond, func() {
				w.mu.Lock()
				delete(w.timers, file)
				_, err := os.Stat(file)
				existed := w.known[file]
				kind := "change"
				switch {
				case err != nil:
					kind = "unlink"
					delete(w.known, file)
				case !existed:
					kind = "add"
					w.known[file] = true
				}
				w.mu.Unlock()
				abs, _ := filepath.Abs(file)
				onEvent(WatchEvent{Kind: kind, File: abs})
			})
			w.mu.Unlock()
		case <-w.w.Errors:
		}
	}
}

// Close stops the watcher.
func (w *Watcher) Close() error {
	select {
	case <-w.done:
	default:
		close(w.done)
	}
	return w.w.Close()
}
