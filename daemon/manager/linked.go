package manager

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// maxWatched limits the files that are watched in linked folders, because macOS keeps each one open.
// Folders beyond it are looked at every few seconds instead.
const maxWatched = 5000

var errTooBig = errors.New("too many files to watch")

// linkedFolder is a folder that a page is served from in place.
type linkedFolder struct {
	page    library.Page
	root    string // where the folder really is
	dirs    []string
	files   int
	watched bool
}

// linkedWatcher follows the folders of linked pages.
type linkedWatcher struct {
	w       *fsnotify.Watcher // nil when the system refused one
	folders map[string]*linkedFolder
}

// linkedPages lists the pages whose folders are followed.
func (m *Manager) linkedPages() map[string]library.Page {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[string]library.Page{}
	for _, p := range m.lib.Pages {
		if p.LinkPath != "" && p.Enabled {
			out[p.ID] = p
		}
	}
	return out
}

func (l *linkedWatcher) unwatch(f *linkedFolder) {
	for _, d := range f.dirs {
		shared := false // another page can be linked to a folder inside or around this one
		for _, o := range l.folders {
			if o != f && o.watched && inside(o.root, d) {
				shared = true
			}
		}
		if !shared {
			_ = l.w.Remove(d)
		}
	}
	f.dirs, f.files, f.watched = nil, 0, false
}

// watch starts following a folder, or takes in the folders that were added to it.
func (l *linkedWatcher) watch(f *linkedFolder) {
	if l.w == nil {
		return
	}
	left := maxWatched
	for _, o := range l.folders {
		if o != f {
			left -= o.files
		}
	}
	real, err := filepath.EvalSymlinks(f.page.LinkPath)
	if err != nil {
		l.unwatch(f)
		return
	}
	var dirs []string
	files := 0
	err = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if files++; files > left {
			return errTooBig
		}
		if d.IsDir() {
			if p != real && hidden(d.Name()) {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
		}
		return nil
	})
	if err != nil || f.root != real {
		l.unwatch(f)
	}
	if err != nil {
		return
	}
	f.root, f.dirs, f.files, f.watched = real, dirs, files, true
	for _, d := range dirs {
		if err := l.w.Add(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
			l.unwatch(f)
			return
		}
	}
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

// watchLinked follows linked folders until ctx ends.
func (m *Manager) watchLinked(ctx context.Context) {
	l := &linkedWatcher{folders: map[string]*linkedFolder{}}
	var events chan fsnotify.Event
	var failures chan error
	if w, err := fsnotify.NewWatcher(); err != nil {
		log.Printf("watching linked folders: %v", err)
	} else {
		defer w.Close()
		l.w, events, failures = w, w.Events, w.Errors
	}
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	check := time.NewTimer(0)
	defer timer.Stop()
	defer check.Stop()
	changed := map[string]bool{}
	var first, found, all time.Time // when the first unread change, the last updates and the last look at every folder were
	plan := func() {
		now := time.Now()
		if first.IsZero() {
			first = now
		}
		timer.Reset(m.scanWait(now, first, found))
	}
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-failures:
			// Changes may have been missed, so look at everything.
			log.Printf("watching linked folders: %v", err)
			all = time.Time{}
			check.Reset(settle)
		case e := <-events:
			if e.Op == fsnotify.Chmod {
				continue
			}
			for id, f := range l.folders {
				if !f.watched || !inside(f.root, e.Name) || e.Name != f.root && hidden(filepath.Base(e.Name)) {
					continue
				}
				if e.Name == f.root && e.Has(fsnotify.Remove|fsnotify.Rename) {
					l.unwatch(f) // a build may put it back
					check.Reset(settle)
				} else if e.Has(fsnotify.Create) {
					if st, err := os.Lstat(e.Name); err == nil && st.IsDir() {
						l.watch(f)
					}
				}
				changed[id] = true
				plan()
			}
		case <-m.focusLinked:
			if !first.IsZero() {
				plan() // a change that was held back can show now
			}
			all = time.Time{}
			check.Reset(0)
		case <-check.C:
			start := time.Now()
			every := start.Sub(all) >= backgroundPace.check
			if every {
				all = start
			}
			pages := m.linkedPages()
			for id, f := range l.folders {
				if p, ok := pages[id]; !ok || p.LinkPath != f.page.LinkPath {
					l.unwatch(f)
					delete(l.folders, id)
				}
			}
			for id, p := range pages {
				f := l.folders[id]
				if f == nil {
					f = &linkedFolder{page: p}
					l.folders[id] = f
				}
				if f.watched && !every {
					continue
				}
				l.watch(f)
				if p.LinkStamp != stamp(p.LinkPath) && !changed[id] {
					changed[id] = true
					plan()
				}
			}
			check.Reset(m.nextCheck(time.Since(start)))
		case <-timer.C:
			first = time.Time{}
			pages := m.linkedPages()
			for id := range changed {
				if p, ok := pages[id]; ok {
					if now := stamp(p.LinkPath); now != p.LinkStamp {
						m.refreshLinked(p, now)
						found = time.Now()
					}
				}
			}
			clear(changed)
		}
	}
}
