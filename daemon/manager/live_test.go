package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// within waits until ok holds and says how long that took.
func within(t *testing.T, limit time.Duration, what string, ok func() bool) time.Duration {
	t.Helper()
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if ok() {
			return time.Since(start)
		}
		if time.Since(start) > limit {
			t.Fatalf("not within %s: %s", limit, what)
		}
	}
}

func follow(t *testing.T, m *Manager) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Watch(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	time.Sleep(200 * time.Millisecond)
}

func TestScanWait(t *testing.T) {
	m := &Manager{}
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for _, c := range []struct {
		name         string
		background   bool
		first, found time.Time
		want         time.Duration
	}{
		{"focused", false, now, ago(time.Second), settle},
		{"constant writing", false, ago(4800 * time.Millisecond), time.Time{}, 200 * time.Millisecond},
		{"held back, then focused", false, ago(10 * time.Second), ago(11 * time.Second), 0},
		{"first change in the background", true, now, time.Time{}, settle},
		{"more changes in the background", true, now, ago(5 * time.Second), 10 * time.Second},
	} {
		m.background.Store(c.background)
		if got := m.scanWait(now, c.first, c.found); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestBackgroundHoldsUpdatesBackUntilFocus(t *testing.T) {
	m, home := open(t)
	follow(t, m)
	m.Focus(false)
	file := filepath.Join(home, "PageDock", "a.html")
	shows := func(text string) func() bool { return func() bool { return len(m.Search(text)) == 1 } }

	write(t, file, "<title>A</title><p>first")
	within(t, 3*time.Second, "first page in the background", shows("first"))
	write(t, file, "<title>A</title><p>second")
	time.Sleep(2 * time.Second)
	if shows("second")() {
		t.Fatal("a second update showed right away in the background")
	}
	m.Focus(true)
	within(t, 1500*time.Millisecond, "held back update after focus", shows("second"))

	m.Focus(false)
	write(t, file, "<title>A</title><p>third")
	m.notify(file)
	if !shows("third")() {
		t.Fatal("a request in the background was not handled at once")
	}
}

func TestLinkedFolderIsFollowed(t *testing.T) {
	m, home := open(t)
	index := write(t, filepath.Join(home, "site", "index.html"), "<title>Site</title><p>one")
	p := publish(t, m, Publish{Path: filepath.Dir(index), Link: true})
	follow(t, m)
	updated := func() time.Time { return m.Page(p.ID).CurrentVersion().UpdatedAt }

	time.Sleep(2500 * time.Millisecond)
	if !updated().Equal(p.CurrentVersion().UpdatedAt) {
		t.Fatal("updated without a change")
	}
	write(t, filepath.Join(home, "site", "css", "a.css"), "p{}")
	within(t, 5*time.Second, "new file in a linked folder", func() bool { return m.Page(p.ID).CurrentVersion().Files == 2 })

	// A build may remove the page for a moment.
	last := updated()
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	within(t, 5*time.Second, "removal noticed", func() bool {
		m.mu.RLock()
		defer m.mu.RUnlock()
		return m.lib.Page(p.ID).LinkStamp == stamp(filepath.Dir(index))
	})
	if !m.Page(p.ID).Missing || !updated().Equal(last) {
		t.Fatal("the page should be missing and otherwise unchanged")
	}
	write(t, index, "<title>Site</title><p>two")
	within(t, 5*time.Second, "page is back", func() bool { return updated().After(last) })

	m.Focus(false)
	time.Sleep(100 * time.Millisecond)
	last = updated()
	write(t, index, "<title>Site</title><p>three")
	m.Focus(true)
	within(t, 2500*time.Millisecond, "change after focus", func() bool { return updated().After(last) })
}

func TestDropFolderBehindALink(t *testing.T) {
	m, home := open(t)
	real := t.TempDir()
	drop := filepath.Join(home, "linked-drop")
	if err := os.Symlink(real, drop); err != nil {
		t.Fatal(err)
	}
	if err := m.PatchSettings(SettingsPatch{DropDir: &drop}); err != nil {
		t.Fatal(err)
	}
	follow(t, m)
	write(t, filepath.Join(real, "b.html"), "<title>B</title>")
	within(t, 4*time.Second, "page behind a link", func() bool { return len(m.State().Pages) == 1 })
}
