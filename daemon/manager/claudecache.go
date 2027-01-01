package manager

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/claudecache"
	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// CachedArtifact is an artifact that was opened in the Claude desktop app on this Mac.
type CachedArtifact struct {
	ID      string    `json:"id"` // its address on claude.ai
	Title   string    `json:"title"`
	Design  string    `json:"design"` // the title of the design that it is a board of, if that is known
	Updated time.Time `json:"updated"`
	// State is "ready", "incomplete" when some of its files are missing, "account" when its
	// content is on claude.ai and not in the page, or "imported".
	State string `json:"state"`
}

// CachedArtifacts is the list so far. It is complete when Done is set.
type CachedArtifacts struct {
	Items []CachedArtifact `json:"items"`
	// Unread counts artifacts that were found but couldn't be read.
	Unread  int    `json:"unread"`
	Checked int    `json:"checked"`
	Total   int    `json:"total"`
	Done    bool   `json:"done"`
	Error   string `json:"error"`
}

// cacheReader keeps what is known about the Claude app's cache between two looks.
type cacheReader struct {
	scanning sync.Mutex // one scan at a time
	scanner  claudecache.Scanner

	mu    sync.Mutex
	found map[string]claudecache.Artifact // by address
	read  map[string]CachedArtifact       // by stamp; the state is empty if it couldn't be read
}

func (m *Manager) scanCache(ctx context.Context, report func(claudecache.Progress)) error {
	m.cache.scanning.Lock()
	defer m.cache.scanning.Unlock()
	var dirs []string
	for _, d := range claudecache.Dirs {
		dirs = append(dirs, filepath.Join(m.home, d))
	}
	err := m.cache.scanner.Scan(ctx, dirs, func(p claudecache.Progress) {
		m.cache.mu.Lock()
		m.cache.found = map[string]claudecache.Artifact{}
		for _, a := range p.Artifacts {
			m.cache.found[a.Address()] = a
		}
		m.cache.mu.Unlock()
		report(p)
	})
	switch {
	case err == nil, ctx.Err() != nil:
		return err
	case errors.Is(err, fs.ErrPermission):
		return library.Errorf("macOS didn't let PageDock read the Claude app's files. Allow PageDock in System Settings › Privacy & Security, or have an agent import your artifacts instead.")
	case errors.Is(err, fs.ErrNotExist):
		return library.Errorf("The Claude desktop app has no saved pages on this Mac. Have an agent import your artifacts instead.")
	}
	return library.Errorf("The Claude app's files can't be read. Have an agent import your artifacts instead.")
}

// unpack copies a cached artifact into a new folder, which the caller removes.
func (m *Manager) unpack(a claudecache.Artifact) (string, error) {
	dir, err := os.MkdirTemp(m.dir, "cache-")
	if err != nil {
		return "", err
	}
	for name, file := range a.Files {
		data, err := claudecache.Read(file)
		if err != nil {
			if name == "index.html" {
				_ = os.RemoveAll(dir)
				return "", err
			}
			continue // reported as missing if the page uses it
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(dst), 0o755), os.WriteFile(dst, data, 0o644)); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

// ClaudeCache lists the artifacts in the Claude desktop app's cache, and reports as it finds them.
// The cache is read only when asked for, and no longer than ctx lasts.
func (m *Manager) ClaudeCache(ctx context.Context, report func(CachedArtifacts)) {
	var last CachedArtifacts
	err := m.scanCache(ctx, func(p claudecache.Progress) {
		out := CachedArtifacts{Items: []CachedArtifact{}, Checked: p.Checked, Total: p.Total}
		have := map[string]bool{}
		m.mu.RLock()
		for _, p := range m.lib.Pages {
			have[p.SourceURL] = true
		}
		m.mu.RUnlock()
		for _, a := range p.Artifacts {
			if ctx.Err() != nil {
				return
			}
			it := m.describe(a)
			if it.State == "" {
				out.Unread++
				continue
			}
			if have[it.ID] {
				it.State = "imported"
			}
			out.Items = append(out.Items, it)
		}
		last = out
		report(out)
	})
	if ctx.Err() != nil {
		return
	}
	if last.Items == nil {
		last.Items = []CachedArtifact{}
	}
	if last.Done = true; err != nil {
		last.Error = err.Error()
	}
	report(last)
}

// describe reads an artifact's title and whether it is complete. It remembers the answer.
func (m *Manager) describe(a claudecache.Artifact) CachedArtifact {
	m.cache.mu.Lock()
	it, ok := m.cache.read[a.Stamp()]
	m.cache.mu.Unlock()
	if ok {
		return it
	}
	if dir, err := m.unpack(a); err == nil {
		defer os.RemoveAll(dir)
		if info, err := ingest.Inspect(dir); err == nil {
			it = CachedArtifact{ID: a.Address(), Title: cachedTitle(a, info), Updated: a.Updated, State: "ready"}
			it.Design, _ = a.Titles()
			if slices.ContainsFunc(ingest.Needs(dir), func(n library.Need) bool { return n.Kind == "claude-data" }) {
				it.State = "account"
			} else if len(ingest.Missing(dir, info.Entry)) > 0 {
				it.State = "incomplete"
			}
		}
	}
	m.cache.mu.Lock()
	defer m.cache.mu.Unlock()
	if m.cache.read == nil {
		m.cache.read = map[string]CachedArtifact{}
	}
	m.cache.read[a.Stamp()] = it
	return it
}

func cachedTitle(a claudecache.Artifact, info ingest.Info) string {
	switch {
	case a.Board != "":
		if design, board := a.Titles(); design != "" && design != board {
			return design + " · " + board
		} else {
			return board
		}
	case info.Title != "":
		return info.Title
	}
	return "Untitled page"
}

// ImportClaudeCache copies the chosen artifacts into the library.
func (m *Manager) ImportClaudeCache(ctx context.Context, ids []string) error {
	m.cache.mu.Lock()
	found := m.cache.found
	m.cache.mu.Unlock()
	if found == nil { // normally the list was shown just before
		if err := m.scanCache(ctx, func(claudecache.Progress) {}); err != nil {
			return err
		}
		m.cache.mu.Lock()
		found = m.cache.found
		m.cache.mu.Unlock()
	}
	failed := false
	for _, id := range ids {
		if a, ok := found[id]; !ok || m.importCached(ctx, a) != nil {
			failed = true
		}
	}
	if failed {
		return library.Errorf("Some pages couldn't be imported. The Claude app may have removed them from its cache. Open them there again, or have an agent import them.")
	}
	return nil
}

func (m *Manager) importCached(ctx context.Context, a claudecache.Artifact) error {
	dir, err := m.unpack(a)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	info, err := ingest.Inspect(dir)
	if err != nil {
		return err
	}
	name := cachedTitle(a, info)
	id, err := m.Publish(ctx, Publish{Path: dir, Name: name, Source: "claude", SourceURL: a.Address(), written: a.Updated})
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.arrived(id)
	m.mu.Unlock()
	m.note(Activity{Kind: "file", Source: "claude", Detail: name, Result: "added", PageID: id})
	m.publish(Event{Type: "changed"})
	return nil
}
