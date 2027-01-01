package manager

import (
	"errors"
	"log"
	"path/filepath"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// pace says how eagerly changes on disk are looked for and shown.
type pace struct {
	check time.Duration // between looks for what the system didn't report, such as changes in linked folders
	gap   time.Duration // between two rounds of updates from the drop folder
}

var (
	focusedPace    = pace{check: 2 * time.Second}
	backgroundPace = pace{check: time.Minute, gap: 15 * time.Second}
)

const (
	settle    = 700 * time.Millisecond // how long files stay unchanged before they are read
	maxSettle = 5 * time.Second        // constant writing doesn't hold an update back longer than this
)

// Focus says whether the person is using the app. If so, changes show at once. Otherwise
// PageDock looks less often to save power. A request from an agent is always handled at once.
func (m *Manager) Focus(on bool) {
	if m.background.Swap(!on) == !on {
		return
	}
	select {
	case m.focus <- struct{}{}:
	default:
	}
}

func (m *Manager) pace() pace {
	if m.background.Load() {
		return backgroundPace
	}
	return focusedPace
}

// nextCheck waits longer when looking took long, so big folders never keep the computer busy.
func (m *Manager) nextCheck(took time.Duration) time.Duration {
	return max(m.pace().check, 50*took)
}

// scanWait is how long to wait before reading the drop folder. first is when the first
// unread change was noticed, and found when the last round of updates was.
func (m *Manager) scanWait(now, first, found time.Time) time.Duration {
	at := now.Add(settle)
	if limit := first.Add(maxSettle); limit.Before(at) {
		at = limit
	}
	if quiet := found.Add(m.pace().gap); quiet.After(at) {
		at = quiet
	}
	return max(0, at.Sub(now))
}

// stamp sums up a folder by its files' names, sizes and times. A folder that is gone has a stamp too.
func stamp(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // a walk doesn't follow a link, not even at its start
	}
	s, _, err := fingerprint(dir)
	if err != nil {
		return "gone"
	}
	return s
}

// linkChange is a change in a linked folder that may still be going on.
type linkChange struct {
	stamp string
	since time.Time
}

// checkLinked updates pages whose linked folder changed. Changes wait in pending until the
// folder is quiet; again says there are some.
func (m *Manager) checkLinked(pending map[string]linkChange) (again bool) {
	var linked []library.Page
	m.mu.RLock()
	for _, p := range m.lib.Pages {
		if p.LinkPath != "" && p.Enabled {
			linked = append(linked, p)
		}
	}
	m.mu.RUnlock()
	for _, p := range linked {
		now := stamp(p.LinkPath)
		if now == p.LinkStamp {
			delete(pending, p.ID)
			continue
		}
		if p.LinkStamp != "" {
			c, waiting := pending[p.ID]
			if !waiting {
				c.since = time.Now()
			}
			if c.stamp != now && time.Since(c.since) < maxSettle {
				pending[p.ID] = linkChange{now, c.since}
				again = true
				continue
			}
		}
		delete(pending, p.ID)
		m.refreshLinked(p, now)
	}
	return again
}

// refreshLinked records a linked folder's new state. Its files are served in place, so they are already live.
func (m *Manager) refreshLinked(old library.Page, stamp string) {
	info, err := ingest.Inspect(old.LinkPath)
	// While a build replaces the folder there may be no page in it. The next change brings it back.
	// A page from before folders were followed only gets its first stamp.
	show := err == nil && info.Root == old.LinkPath && old.LinkStamp != ""
	err = m.Update(func(l *library.Library) error {
		p := l.Page(old.ID)
		if p == nil {
			return library.ErrNotFound
		}
		p.LinkStamp = stamp
		if !show {
			return nil
		}
		now := time.Now().UTC()
		for i := range p.Versions {
			if v := &p.Versions[i]; v.Number == p.Current {
				v.Entry, v.Files, v.Bytes, v.Externals, v.Loads, v.UpdatedAt = info.Entry, info.Files, info.Bytes, info.Externals, nil, now
			}
		}
		p.UpdatedAt = now
		m.setText(p)
		return nil
	})
	switch {
	case err != nil && !errors.Is(err, library.ErrNotFound):
		log.Printf("linked folder %s: %v", old.LinkPath, err)
	case err == nil && show:
		m.note(Activity{Kind: "file", Source: old.Source, Detail: old.LinkPath, Result: "updated", PageID: old.ID})
	}
}
