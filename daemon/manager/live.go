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
	check time.Duration // between looks for what the system didn't report
	gap   time.Duration // between two rounds of updates
}

var (
	livePace       = pace{check: 2 * time.Second}
	backgroundPace = pace{check: time.Minute, gap: 15 * time.Second}
)

const (
	settle    = 700 * time.Millisecond // how long files stay unchanged before they are read
	maxSettle = 5 * time.Second        // constant writing doesn't hold an update back longer than this
)

// cooldown is how long changes keep showing at once after the person leaves the app, or after
// the last change since then.
const cooldown = 5 * time.Minute

// Focus says whether the person is using the app. If so, changes show at once. Some time after
// they leave, PageDock looks less often to save power. A request from an agent is always handled at once.
func (m *Manager) Focus(on bool) {
	if !on && !m.background.Load() {
		m.liveUntil.Store(time.Now().Add(cooldown).UnixNano())
	}
	if m.background.Swap(!on) == !on {
		return
	}
	for _, c := range []chan struct{}{m.focus, m.focusLinked} {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) cool() bool {
	return m.background.Load() && time.Now().UnixNano() >= m.liveUntil.Load()
}

// stayLive restarts the time until PageDock looks less often. Once it does, only focus ends that.
func (m *Manager) stayLive() {
	if !m.cool() {
		m.liveUntil.Store(time.Now().Add(cooldown).UnixNano())
	}
}

func (m *Manager) pace() pace {
	if m.cool() {
		return backgroundPace
	}
	return livePace
}

// nextCheck waits longer when looking took long, so big folders never keep the computer busy.
func (m *Manager) nextCheck(took time.Duration) time.Duration {
	return max(m.pace().check, 50*took)
}

// scanWait is how long to wait before reading a changed folder. first is when the first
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
		m.stayLive()
		m.note(Activity{Kind: "file", Source: old.Source, Detail: old.LinkPath, Result: "updated", PageID: old.ID})
	}
}
