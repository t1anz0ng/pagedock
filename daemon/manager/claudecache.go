package manager

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/claudecache"
	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// CachedArtifact is an artifact that was opened in the Claude desktop app on this Mac.
type CachedArtifact struct {
	ID      string    `json:"id"` // its address on claude.ai
	Title   string    `json:"title"`
	Updated time.Time `json:"updated"`
	// State is "ready", "incomplete" when some of its files are missing, "account" when its
	// content is on claude.ai and not in the page, or "imported".
	State string `json:"state"`
}

type CachedArtifacts struct {
	Items []CachedArtifact `json:"items"`
	// Unread counts artifacts that were found but couldn't be read.
	Unread int `json:"unread"`
}

func (m *Manager) findCached() ([]claudecache.Artifact, error) {
	var all []claudecache.Artifact
	var problem error
	seen := false
	for _, d := range claudecache.Dirs {
		list, err := claudecache.Find(filepath.Join(m.home, d))
		switch {
		case err == nil:
			seen = true
		case !errors.Is(err, fs.ErrNotExist) && problem == nil:
			problem = err
		}
		for _, a := range list {
			i := slices.IndexFunc(all, func(o claudecache.Artifact) bool { return o.Address() == a.Address() })
			if i < 0 {
				all = append(all, a)
			} else if a.Updated.After(all[i].Updated) {
				all[i] = a
			}
		}
	}
	switch {
	case len(all) > 0:
		return all, nil
	case errors.Is(problem, fs.ErrPermission):
		return nil, library.Errorf("macOS didn't let PageDock read the Claude app's files. Allow PageDock in System Settings › Privacy & Security, or have an agent import your artifacts instead.")
	case problem != nil:
		return nil, library.Errorf("The Claude app's files can't be read. Have an agent import your artifacts instead.")
	case !seen:
		return nil, library.Errorf("The Claude desktop app has no saved pages on this Mac. Have an agent import your artifacts instead.")
	}
	return nil, nil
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

// ClaudeCache lists the artifacts in the Claude desktop app's cache. It is read only when asked for.
func (m *Manager) ClaudeCache() (CachedArtifacts, error) {
	out := CachedArtifacts{Items: []CachedArtifact{}}
	list, err := m.findCached()
	if err != nil {
		return out, err
	}
	have := map[string]bool{}
	m.mu.RLock()
	for _, p := range m.lib.Pages {
		have[p.SourceURL] = true
	}
	m.mu.RUnlock()
	for _, a := range list {
		dir, err := m.unpack(a)
		if err != nil {
			out.Unread++
			continue
		}
		info, err := ingest.Inspect(dir)
		if err != nil {
			out.Unread++
			_ = os.RemoveAll(dir)
			continue
		}
		it := CachedArtifact{ID: a.Address(), Title: cachedTitle(a, info), Updated: a.Updated, State: "ready"}
		switch {
		case have[it.ID]:
			it.State = "imported"
		case slices.ContainsFunc(ingest.Needs(dir), func(n library.Need) bool { return n.Kind == "claude-data" }):
			it.State = "account"
		case len(ingest.Missing(dir, info.Entry)) > 0:
			it.State = "incomplete"
		}
		out.Items = append(out.Items, it)
		_ = os.RemoveAll(dir)
	}
	return out, nil
}

func cachedTitle(a claudecache.Artifact, info ingest.Info) string {
	switch {
	case a.Board != "":
		return a.Board
	case info.Title != "":
		return info.Title
	}
	return "Untitled page"
}

// ImportClaudeCache copies the chosen artifacts into the library.
func (m *Manager) ImportClaudeCache(ctx context.Context, ids []string) error {
	list, err := m.findCached()
	if err != nil {
		return err
	}
	failed := false
	for _, id := range ids {
		i := slices.IndexFunc(list, func(a claudecache.Artifact) bool { return a.Address() == id })
		if i < 0 || m.importCached(ctx, list[i]) != nil {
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
