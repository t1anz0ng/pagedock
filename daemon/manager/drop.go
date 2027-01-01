package manager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/t1anz0ng/pagedock/daemon/host"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// Config is written to ~/.pagedock/config.json so that agents can find the drop folder.
type Config struct {
	DropDir   string `json:"dropDir"`
	NotifyURL string `json:"notifyUrl"`
	BaseURL   string `json:"baseUrl"`
}

func (m *Manager) writeConfig() error {
	m.mu.RLock()
	s := m.lib.Settings
	m.mu.RUnlock()
	if err := os.MkdirAll(s.DropDir, 0o755); err != nil {
		return err
	}
	base := fmt.Sprintf("http://localhost:%d", s.Port)
	data, _ := json.MarshalIndent(Config{DropDir: s.DropDir, NotifyURL: base + host.NotifyPath, BaseURL: base}, "", "  ")
	file := filepath.Join(m.home, ".pagedock", "config.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	// Kept in a file because a link that opens an agent can't hold all of it.
	if err := os.WriteFile(filepath.Join(m.home, ".pagedock", "migrate.md"), []byte(MigratePrompt), 0o644); err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// checkDropDir refuses folders where scanning would sweep up unrelated files.
func (m *Manager) checkDropDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return library.Errorf("Choose a folder.")
	}
	dir = filepath.Clean(dir)
	for _, d := range []string{"", "Desktop", "Documents", "Downloads", "Library"} {
		if dir == filepath.Join(m.home, d) {
			return library.Errorf("Choose a folder made for PageDock, not %s itself.", filepath.Base(dir))
		}
	}
	for _, d := range []string{m.home, m.dir} {
		if rel, err := filepath.Rel(dir, d); err == nil && filepath.IsLocal(rel) {
			return library.Errorf("That folder contains PageDock's own files. Choose another one.")
		}
	}
	if rel, err := filepath.Rel(m.dir, dir); err == nil && filepath.IsLocal(rel) {
		return library.Errorf("That folder belongs to PageDock. Choose another one.")
	}
	if list, err := os.ReadDir(dir); err == nil && len(list) > 200 {
		return library.Errorf("That folder already holds a lot of files. Choose an empty one.")
	}
	return nil
}

func moveAway(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	// The drop folder can be on another disk.
	if st, err := os.Stat(from); err != nil {
		return err
	} else if st.IsDir() {
		if err := os.CopyFS(to, os.DirFS(from)); err != nil {
			return err
		}
	} else {
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return os.RemoveAll(from)
}

// dropItem is one page found in the drop folder.
type dropItem struct {
	rel     string   // path relative to the drop folder
	place   []string // folder names above it
	changed time.Time
	hash    string
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") || name == "node_modules" }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// maxDepth is how many folders deep the drop folder is read.
const maxDepth = 8

// isPage reports whether a folder is one page. entry is the main file of the page it is known to hold, if any.
func isPage(dir, entry string) bool {
	return exists(filepath.Join(dir, "index.html")) || exists(filepath.Join(dir, "package.json")) || entry != "" && exists(filepath.Join(dir, entry))
}

// findDrops lists the pages under dir. A folder with an index.html is one page; other folders are places.
// known maps the paths of pages that were read before to their main files.
func findDrops(dir string, place []string, known map[string]string) []dropItem {
	var out []dropItem
	list, _ := os.ReadDir(filepath.Join(append([]string{dir}, place...)...))
	for _, e := range list {
		if hidden(e.Name()) {
			continue
		}
		rel := filepath.Join(append(append([]string{}, place...), e.Name())...)
		full := filepath.Join(dir, rel)
		if e.IsDir() {
			if page, ok := strings.CutSuffix(e.Name(), "_files"); ok && (exists(filepath.Join(filepath.Dir(full), page+".html")) || exists(filepath.Join(filepath.Dir(full), page+".htm"))) {
				continue // assets that belong to the page beside it
			}
			if !isPage(full, known[rel]) {
				if len(place) < maxDepth {
					out = append(out, findDrops(dir, append(append([]string{}, place...), e.Name()), known)...)
				}
				continue
			}
		} else {
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".html", ".htm", ".zip":
			default:
				continue
			}
			if !e.Type().IsRegular() {
				continue
			}
		}
		hash, changed, err := fingerprint(full)
		if err != nil {
			continue
		}
		out = append(out, dropItem{rel: rel, place: place, changed: changed, hash: hash})
	}
	return out
}

// fingerprint hashes a file's content. Folders are hashed by file name, size and time, to stay quick.
func fingerprint(path string) (string, time.Time, error) {
	h := sha256.New()
	var last time.Time
	st, err := os.Stat(path)
	if err != nil {
		return "", last, err
	}
	if !st.IsDir() {
		f, err := os.Open(path)
		if err != nil {
			return "", last, err
		}
		defer f.Close()
		_, err = io.Copy(h, f)
		return hex.EncodeToString(h.Sum(nil)), st.ModTime(), err
	}
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != path && hidden(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(path, p)
			fmt.Fprintf(h, "%s\x00%d\x00%d\n", rel, info.Size(), info.ModTime().UnixNano())
			if info.ModTime().After(last) {
				last = info.ModTime()
			}
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), last, err
}

// Scan reads the drop folder and publishes what is new or changed. Files written less than
// settle ago are left for the next scan; again says there were some. It returns the ids of
// published pages and the problems found, keyed by relative path. kind says who asked: "agent" or "file".
func (m *Manager) Scan(ctx context.Context, kind string, settle time.Duration) (ids []string, problems map[string]string, again bool) {
	m.scan.Lock()
	defer m.scan.Unlock()
	m.mu.RLock()
	dir := m.lib.Settings.DropDir
	known, entries := map[string]library.Page{}, map[string]string{}
	for _, p := range m.lib.Pages {
		if p.DropPath != "" {
			known[p.DropPath], entries[p.DropPath] = p, p.CurrentVersion().Entry
		}
	}
	m.mu.RUnlock()
	problems = map[string]string{}
	fail := func(rel string, err error) {
		problems[rel] = err.Error()
		// The same file is tried again on every scan, but is worth mentioning once.
		if last := m.failed[rel]; last != err.Error() {
			m.failed[rel] = err.Error()
			m.note(Activity{Kind: kind, Detail: rel + ": " + err.Error(), Result: "failed"})
		}
	}
	for _, it := range findDrops(dir, nil, entries) {
		old, seen := known[it.rel]
		if seen && old.DropHash == it.hash {
			continue
		}
		if settle > 0 && time.Since(it.changed) < settle {
			again = true
			continue
		}
		r := Publish{PageID: old.ID, Path: filepath.Join(dir, it.rel), dropPath: it.rel, dropHash: it.hash, written: it.changed}
		if !seen {
			var err error
			if r.CategoryID, r.FolderID, err = m.ensurePlace(it.place); err != nil {
				fail(it.rel, err)
				continue
			}
		}
		id, err := m.Publish(ctx, r)
		if err != nil {
			fail(it.rel, err)
			continue
		}
		delete(m.failed, it.rel)
		ids = append(ids, id)
		a := Activity{Kind: kind, Detail: it.rel, Result: "added", PageID: id}
		if seen {
			a.Result = "updated"
		}
		m.mu.Lock()
		if p := m.lib.Page(id); p != nil {
			a.Source = p.Source
		}
		if !seen {
			m.arrived(id)
		}
		m.mu.Unlock()
		m.note(a)
	}
	return ids, problems, again
}

// arrived adds a page to the import in progress, or starts a new one. The caller holds mu.
func (m *Manager) arrived(id string) {
	now := time.Now().UTC()
	if now.Sub(m.batch.Time) > importGap {
		m.batch.PageIDs = nil
	}
	m.batch.Time = now
	if !slices.Contains(m.batch.PageIDs, id) {
		m.batch.PageIDs = append(m.batch.PageIDs, id)
	}
}

// ensurePlace turns folder names into a category and folder, adding those that are missing.
func (m *Manager) ensurePlace(place []string) (categoryID, folderID string, err error) {
	if len(place) == 0 || strings.EqualFold(place[0], library.InboxSlug) {
		return "", "", nil
	}
	find := func(l *library.Library) bool {
		categoryID, folderID = "", ""
		for _, c := range l.Categories {
			if strings.EqualFold(c.Name, place[0]) {
				categoryID = c.ID
				break
			}
		}
		if categoryID == "" {
			return false
		}
	next:
		for _, name := range place[1:] {
			for _, f := range l.Folders {
				if f.CategoryID == categoryID && f.ParentID == folderID && strings.EqualFold(f.Name, name) {
					folderID = f.ID
					continue next
				}
			}
			return false
		}
		return true
	}
	m.mu.RLock()
	ok := find(&m.lib)
	m.mu.RUnlock()
	if ok {
		return categoryID, folderID, nil
	}
	err = m.Update(func(l *library.Library) error {
		for !find(l) {
			if categoryID == "" {
				if _, err := l.AddCategory(newID(), place[0], "", ""); err != nil {
					return err
				}
				continue
			}
			depth := 1
			for id := folderID; id != ""; id = l.Folder(id).ParentID {
				depth++
			}
			if _, err := l.AddFolder(newID(), place[depth], categoryID, folderID); err != nil {
				return err
			}
		}
		return nil
	})
	return categoryID, folderID, err
}

type notifyPage struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Link    string `json:"link"`
	Version int    `json:"version"`
	File    string `json:"file"`
	// Online says what the page still needs the internet for.
	Online       []library.Need `json:"online"`
	MissingFiles []string       `json:"missingFiles"`
}

// notify handles a call from an agent: read the drop folder now and report the pages' addresses.
func (m *Manager) notify(path string) any {
	ids, problems, _ := m.Scan(context.Background(), "agent", 0)
	m.mu.RLock()
	dir := m.lib.Settings.DropDir
	m.mu.RUnlock()
	rel := ""
	if path != "" {
		if r, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(r) {
			rel = r
		} else {
			problems[path] = "That path is outside the drop folder " + dir
		}
	}
	pages := []notifyPage{}
	for _, p := range m.State().Pages {
		match := rel != "" && p.DropPath != "" && (p.DropPath == rel || strings.HasPrefix(rel, p.DropPath+string(filepath.Separator)))
		for _, id := range ids {
			match = match || id == p.ID
		}
		if match {
			if !slices.Contains(ids, p.ID) {
				m.note(Activity{Kind: "agent", Source: p.Source, Detail: p.DropPath, Result: "unchanged", PageID: p.ID})
			}
			pages = append(pages, notifyPage{Name: p.Name, URL: p.URL, Link: p.Link, Version: p.Current, File: filepath.Join(dir, p.DropPath), Online: p.Online, MissingFiles: p.MissingFiles})
		}
	}
	return map[string]any{"ok": len(problems) == 0, "pages": pages, "problems": problems}
}

// Watch follows the drop folder until ctx ends.
func (m *Manager) Watch(ctx context.Context) {
	for ctx.Err() == nil {
		if err := m.watchOnce(ctx); err != nil {
			log.Printf("watching the drop folder: %v", err)
			select {
			case <-ctx.Done():
			case <-m.watch:
			case <-time.After(10 * time.Second):
			}
		}
	}
}

var errDropGone = errors.New("the drop folder was removed")

// watchOnce returns nil when the drop folder setting changes.
func (m *Manager) watchOnce(ctx context.Context) error {
	m.mu.RLock()
	dir := m.lib.Settings.DropDir
	m.mu.RUnlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // a walk doesn't follow a link, not even at its start
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	addAll := func(root string) {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if p != dir && hidden(d.Name()) {
				return filepath.SkipDir
			}
			_ = w.Add(p)
			return nil
		})
	}
	addAll(dir)
	timer := time.NewTimer(0) // the first scan picks up what arrived while PageDock was closed
	defer timer.Stop()
	check := time.NewTimer(0)
	defer check.Stop()
	var first, found time.Time // when the first unread change was noticed, and when the last updates were
	seen, pending := stamp(dir), map[string]linkChange{}
	changed := func() {
		now := time.Now()
		if first.IsZero() {
			first = now
		}
		timer.Reset(m.scanWait(now, first, found))
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-m.watch:
			return nil
		case err := <-w.Errors:
			return err
		case e := <-w.Events:
			if e.Op == fsnotify.Chmod {
				continue
			}
			if e.Name == dir && e.Has(fsnotify.Remove|fsnotify.Rename) {
				return errDropGone
			}
			if e.Has(fsnotify.Create) {
				if st, err := os.Lstat(e.Name); err == nil && st.IsDir() {
					addAll(e.Name)
				}
			}
			changed()
		case <-m.focus:
			if !first.IsZero() {
				changed() // a change that was held back can show now
			}
			if m.background.Load() {
				check.Reset(m.nextCheck(0))
			} else {
				check.Reset(0)
			}
		case <-check.C:
			start := time.Now()
			// The system doesn't report every change, for example on network disks.
			if first.IsZero() {
				if now := stamp(dir); now == "gone" {
					return errDropGone
				} else if now != seen {
					seen = now
					addAll(dir)
					changed()
				}
			}
			again := m.checkLinked(pending)
			took := time.Since(start)
			if again {
				check.Reset(max(settle, 50*took))
			} else {
				check.Reset(m.nextCheck(took))
			}
		case <-timer.C:
			first, seen = time.Time{}, stamp(dir)
			ids, problems, again := m.Scan(ctx, "file", settle)
			if len(ids) > 0 {
				found = time.Now()
			}
			for p, msg := range problems {
				log.Printf("drop folder: %s: %s", p, msg)
			}
			if again {
				changed()
			}
		}
	}
}
