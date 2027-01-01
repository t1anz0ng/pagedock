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
	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// Config is written to ~/.pagedock/config.json so that agents can find the drop folder.
type Config struct {
	DropDir   string `json:"dropDir"`
	VaultDir  string `json:"vaultDir"` // the same folder, by the name people see
	NotifyURL string `json:"notifyUrl"`
	BaseURL   string `json:"baseUrl"`
}

func (m *Manager) writeConfig() error {
	m.mu.RLock()
	s := m.lib.Settings
	port := m.shared()
	m.mu.RUnlock()
	if err := m.makeVault(); err != nil {
		log.Printf("the Vault isn't there: %v", err) // its disk may not be connected; the library works without it
	}
	base := fmt.Sprintf("http://localhost:%d", port)
	data, _ := json.MarshalIndent(Config{DropDir: s.DropDir, VaultDir: s.DropDir, NotifyURL: base + host.NotifyPath, BaseURL: base}, "", "  ")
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
	if list, err := os.ReadDir(dir); err == nil && len(list) > 200 && !isVault(dir) {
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

func (it dropItem) isDir(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, it.rel))
	return err == nil && st.IsDir()
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") || name == "node_modules" }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// maxDepth is how many folders deep the drop folder is read.
const maxDepth = 8

// isPage reports whether a folder is one page. entry is the main file of the page it is known to hold, if any.
func isPage(dir, entry string) bool {
	return exists(filepath.Join(dir, "index.html")) || exists(filepath.Join(dir, "package.json")) || entry != "" && exists(filepath.Join(dir, entry))
}

// wasPage reports whether a folder that doesn't look like a page is one that was moved by hand.
func wasPage(dir string, gone []library.Page) bool {
	for _, p := range gone {
		if e := p.CurrentVersion().Entry; e != "" && exists(filepath.Join(dir, e)) {
			if hash, _, err := fingerprint(dir); err == nil && hash == p.DropHash {
				return true
			}
		}
	}
	return false
}

// movedPage finds the page that an unknown item was before someone moved or renamed it: its content
// is the same. When several match, only one with the same name counts. It returns "" when that isn't clear.
func movedPage(it dropItem, gone []library.Page) string {
	var same, named []string
	for _, p := range gone {
		if p.DropHash == it.hash {
			same = append(same, p.ID)
			if filepath.Base(p.DropPath) == filepath.Base(it.rel) {
				named = append(named, p.ID)
			}
		}
	}
	switch {
	case len(named) == 1:
		return named[0]
	case len(same) == 1:
		return same[0]
	}
	return ""
}

// follow ties a page to the new path of its file, and files it where the file is now.
func (m *Manager) follow(id string, it dropItem) error {
	p := m.Page(id)
	if p == nil {
		return library.ErrNotFound
	}
	cat, folder := p.CategoryID, p.FolderID
	if from := filepath.Dir(p.DropPath); from != filepath.Dir(it.rel) { // a new name alone leaves the page where it was filed
		var err error
		if cat, folder, err = m.ensurePlace(it.place); err != nil {
			return err
		}
	}
	return m.Update(func(l *library.Library) error {
		p := l.Page(id)
		if p == nil {
			return library.ErrNotFound
		}
		old, moving := p.DropPath, p.DropMove
		p.DropPath, p.DropMove = it.rel, false
		former(p, old)
		if moving && filepath.Join(it.place...) == usablePlace(l, p) {
			return nil // PageDock moved it and was stopped before it could say so, or the folder around it was renamed
		}
		return l.PlacePage(p, p.Name, cat, folder)
	})
}

// findDrops lists the pages under dir. A folder with an index.html is one page; other folders are places.
// known maps the paths of pages that were read before to their main files, and gone holds the pages
// whose files aren't there, which may have been moved here.
func findDrops(dir string, place []string, known map[string]string, gone []library.Page) []dropItem {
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
			if !isPage(full, known[rel]) && !wasPage(full, gone) {
				if len(place) < maxDepth {
					out = append(out, findDrops(dir, append(append([]string{}, place...), e.Name()), known, gone)...)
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
	problems = map[string]string{}
	fail := func(rel string, err error) {
		problems[rel] = err.Error()
		// The same file is tried again on every scan, but is worth mentioning once.
		if last := m.failed[rel]; last != err.Error() {
			m.failed[rel] = err.Error()
			m.note(Activity{Kind: kind, Detail: rel + ": " + err.Error(), Result: "failed"})
		}
	}
	waiting, unmoved := m.bringFiles(settle)
	for rel, err := range unmoved {
		fail(rel, err)
	}
	m.mu.RLock()
	dir := m.lib.Settings.DropDir
	known, entries := map[string]library.Page{}, map[string]string{}
	var gone []library.Page
	for _, p := range m.lib.Pages {
		if p.DropPath != "" {
			known[p.DropPath], entries[p.DropPath] = p, p.CurrentVersion().Entry
		}
	}
	m.mu.RUnlock()
	for rel, p := range known {
		if _, err := os.Lstat(filepath.Join(dir, rel)); errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, p)
		}
	}
	again = len(waiting) > len(unmoved)
	items := findDrops(dir, nil, entries, gone)
	found := map[string]bool{}
	for _, it := range items {
		found[it.rel] = true
	}
	for _, it := range items { // on most disks, the old path still answers after only upper and lower case changed
		if _, seen := known[it.rel]; !seen {
			for rel, p := range known {
				if !found[rel] && strings.EqualFold(rel, it.rel) && !slices.ContainsFunc(gone, func(g library.Page) bool { return g.ID == p.ID }) {
					gone = append(gone, p)
				}
			}
		}
	}
	// Folders that were renamed or moved by hand take their category or folder in PageDock along.
	l := m.snapshot()
	folders := findRenamed(&l, items, known, gone)
	for _, r := range folders {
		if err := m.followFolder(r); err != nil {
			fail(r.to, err)
		}
	}
	// Files at known paths are read first, so that nothing unread is replaced below.
	slices.SortStableFunc(items, func(a, b dropItem) int {
		_, x := known[a.rel]
		_, y := known[b.rel]
		switch {
		case x && !y:
			return -1
		case y && !x:
			return 1
		}
		return 0
	})
	var list *vaultFile // what the Vault says about its pages; read when something is new
	for _, it := range items {
		if waiting[it.rel] {
			continue
		}
		old, seen := known[it.rel]
		id := pageIn(folders, it, gone)
		if id == "" {
			id = movedPage(it, gone)
		}
		if !seen && id != "" {
			if err := m.follow(id, it); err != nil {
				fail(it.rel, err)
				continue
			}
			gone = slices.DeleteFunc(gone, func(p library.Page) bool { return p.ID == id })
			now := m.Page(id)
			if old, seen = now.Page, true; old.DropHash == it.hash {
				delete(m.failed, it.rel)
				m.stayLive()
				ids = append(ids, id)
				m.note(Activity{Kind: kind, Source: now.Source, Detail: it.rel, Result: "updated", PageID: id})
			}
		}
		if seen && old.DropHash == it.hash {
			continue
		}
		if settle > 0 && time.Since(it.changed) < settle {
			again = true
			continue
		}
		if seen && m.sameReact(&old, it) {
			if err := m.Update(func(l *library.Library) error {
				if p := l.Page(old.ID); p != nil {
					p.DropHash = it.hash
				}
				return nil
			}); err != nil {
				fail(it.rel, err)
			} else {
				delete(m.failed, it.rel) // such as a mistake that was undone
			}
			continue
		}
		r := Publish{PageID: old.ID, Path: filepath.Join(dir, it.rel), dropPath: it.rel, dropHash: it.hash, written: it.changed}
		if !seen {
			if ok, err := m.claim(it); ok || err != nil {
				if err != nil {
					fail(it.rel, err)
				}
				continue
			}
			if p := m.returned(it.rel); p != nil {
				// The page was filed elsewhere in PageDock, and an agent saved to its old path.
				now := filepath.Join(dir, p.DropPath)
				if p.DropPath != "" && there(now) {
					if unread(now, &p.Page) {
						again = true
						continue
					}
					if it.isDir(dir) {
						if err := ingest.Check(r.Path); err != nil {
							fail(it.rel, err)
							continue
						}
					}
					if err := m.setAside(now, p.ID); err != nil {
						fail(it.rel, err)
						continue
					}
					// It takes the place and name that the page's file has now.
					if strings.EqualFold(filepath.Ext(now), filepath.Ext(r.Path)) && sidecar(r.Path) == "" && os.Rename(r.Path, now) == nil {
						m.removeLeft(filepath.Dir(it.rel))
						r.Path, r.dropPath = now, p.DropPath
					}
				}
				r.PageID, r.refile, seen = p.ID, r.dropPath == it.rel, true
			}
		}
		if !seen {
			if list == nil {
				v := readVault(dir)
				list = &v
			}
			placed, err := m.saved(dir, it, list, &r)
			if err == nil && !placed {
				l := m.snapshot()
				var place []string
				place, r.refile = placeNow(&l, it.place) // an agent may still write to a folder's old path
				r.CategoryID, r.FolderID, err = m.ensurePlace(place)
			}
			if err != nil {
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
		if m.remade != nil {
			m.remade[id] = true
		}
		m.stayLive()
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
	m.renewConverted()
	m.moveFiles()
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
			if strings.EqualFold(c.Name, place[0]) || strings.EqualFold(dirName(c.Name), place[0]) {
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
				if f.CategoryID == categoryID && f.ParentID == folderID && (strings.EqualFold(f.Name, name) || strings.EqualFold(dirName(f.Name), name)) {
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
			problems[path] = "That path is outside the Vault " + dir
		}
	}
	pages := []notifyPage{}
	all := m.State().Pages
	asked, longest := "", 0 // the page whose path, or old path, is the closest one
	for _, p := range all {
		for _, f := range append([]string{p.DropPath}, p.DropFormer...) {
			if f != "" && len(f) > longest && (f == rel || strings.HasPrefix(rel, f+sep)) {
				asked, longest = p.ID, len(f)
			}
		}
	}
	for _, p := range all {
		if p.ID == asked || slices.Contains(ids, p.ID) {
			if !slices.Contains(ids, p.ID) {
				m.note(Activity{Kind: "agent", Source: p.Source, Detail: p.DropPath, Result: "unchanged", PageID: p.ID})
			}
			pages = append(pages, notifyPage{Name: p.Name, URL: p.URL, Link: p.Link, Version: p.Current, File: filepath.Join(dir, p.DropPath), Online: p.Online, MissingFiles: p.MissingFiles})
		}
	}
	if ext := strings.ToLower(filepath.Ext(rel)); asked == "" && (ext == ".jsx" || ext == ".tsx") && exists(path) {
		problems[rel] = "That is React code, not a page. Build it into one HTML file that works offline, and save that instead."
	}
	return map[string]any{"ok": len(problems) == 0, "pages": pages, "problems": problems}
}

// Watch follows the drop folder and linked folders until ctx ends.
func (m *Manager) Watch(ctx context.Context) {
	done := make(chan struct{})
	go func() { m.watchLinked(ctx); close(done) }()
	defer func() { <-done }()
	kept := make(chan struct{})
	go func() { m.keepVault(ctx); close(kept) }()
	defer func() { <-kept }()
	last := ""
	for ctx.Err() == nil {
		err := m.watchOnce(ctx)
		if err == nil {
			last = ""
			continue
		}
		if err.Error() != last { // a folder can be away for long
			last = err.Error()
			log.Printf("watching the Vault: %v", err)
		}
		m.noteAway()
		wait := 10 * time.Second
		if errors.Is(err, errDropGone) {
			wait = m.pace().check
		}
		select {
		case <-ctx.Done():
		case <-m.watch:
		case <-m.focus:
		case <-time.After(wait):
		}
	}
}

var errDropGone = errors.New("the folder is away")

// watchOnce returns nil when the drop folder setting changes.
func (m *Manager) watchOnce(ctx context.Context) error {
	m.mu.RLock()
	dir := m.lib.Settings.DropDir
	m.mu.RUnlock()
	if err := m.makeVault(); err != nil {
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
	seen := stamp(dir)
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
			check.Reset(0)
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
			check.Reset(m.nextCheck(time.Since(start)))
		case <-timer.C:
			first, seen = time.Time{}, stamp(dir)
			ids, problems, again := m.Scan(ctx, "file", settle)
			m.noteAway()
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
