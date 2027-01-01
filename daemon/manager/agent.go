package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// AgentNote describes a page to an agent: its name, its link and the file to edit. A page that is
// only kept in the library first gets a file in the drop folder, because edits are read from there.
func (m *Manager) AgentNote(id string) (string, error) {
	m.scan.Lock()
	defer m.scan.Unlock()
	p := m.Page(id)
	if p == nil {
		return "", library.ErrNotFound
	}
	root, entry, err := m.editable(p)
	if err != nil {
		return "", err
	}
	how := "Edit that file and save it to the same path. PageDock then updates the page."
	if p.LinkPath != "" {
		how = "Edit that file and save it to the same path. The page shows the change when it is reloaded."
	}
	if src := filepath.Dir(root); ingest.IsOutput(root) && exists(filepath.Join(src, "package.json")) {
		how += " It is built output, so change the source in " + src + " and build it again."
	}
	if p = m.Page(id); p.DropVersion != 0 && p.DropVersion != p.Current {
		how += fmt.Sprintf(" The page now shows version %d, which differs from that file. Start from the copy in %s, but don't edit the copy.", p.Current, filepath.Join(p.Root, p.CurrentVersion().Entry))
	}
	return fmt.Sprintf("Title: %s\nLink: %s\nFile: %s\n%s\n", p.Name, p.Link, filepath.Join(root, entry), how), nil
}

// editable finds the folder and file whose edits update a page. The caller holds scan.
func (m *Manager) editable(p *PageView) (root, entry string, err error) {
	if p.LinkPath != "" {
		return p.LinkPath, p.CurrentVersion().Entry, nil
	}
	m.mu.RLock()
	drop := m.lib.Settings.DropDir
	m.mu.RUnlock()
	zip := ""
	if p.DropPath != "" {
		full := filepath.Join(drop, p.DropPath)
		st, err := os.Stat(full)
		switch {
		case err != nil: // the file was removed, but the page is still in the library
		case st.IsDir():
			if info, err := ingest.Inspect(full); err == nil && isPage(full, p.CurrentVersion().Entry) {
				return info.Root, info.Entry, nil
			}
		case strings.EqualFold(filepath.Ext(full), ".zip"):
			if hash, _, err := fingerprint(full); err != nil || hash != p.DropHash {
				return "", "", library.Errorf("PageDock is still reading %s. Try again in a moment.", filepath.Base(full))
			}
			zip = full
		default:
			return filepath.Dir(full), filepath.Base(full), nil
		}
	}
	return m.handOver(p, drop, zip)
}

// handOver copies the version being served into the drop folder and ties the page to that copy.
// A zip that the page came from is kept inside the new folder, hidden so that it isn't read again.
func (m *Manager) handOver(p *PageView, drop, zip string) (root, entry string, err error) {
	info, err := ingest.Inspect(p.Root)
	if err != nil {
		return "", "", err
	}
	m.mu.RLock()
	l := clone(m.lib)
	m.mu.RUnlock()
	used := func(rel string) bool {
		return exists(filepath.Join(drop, rel)) || slices.ContainsFunc(l.Pages, func(o library.Page) bool { return strings.EqualFold(o.DropPath, rel) })
	}

	// Mirror where the page is filed, unless the scan wouldn't look there.
	var names []string
	for f := l.Folder(p.FolderID); f != nil; f = l.Folder(f.ParentID) {
		names = append(names, f.Name)
	}
	if c := l.Category(p.CategoryID); c != nil {
		names = append(names, c.Name)
	}
	slices.Reverse(names)
	place := filepath.Join(names...)
	for i, n := range names {
		if i == maxDepth || len(n) > 200 || hidden(n) || strings.HasSuffix(n, "_files") || strings.ContainsAny(n, "/:") || isPage(filepath.Join(append([]string{drop}, names[:i+1]...)...), "") {
			place = ""
			break
		}
	}

	single := info.Files == 1 && info.Entry == "index.html" && zip == ""
	base := filepath.Join(place, p.Slug)
	for n := 2; used(base) || used(base+".html") || used(base+".htm") || used(base+"_files"); n++ {
		base = filepath.Join(place, fmt.Sprintf("%s-%d", p.Slug, n))
	}
	rel := base
	if single {
		rel += ".html"
	}
	full := filepath.Join(drop, rel)

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", "", err
	}
	tmp := filepath.Join(drop, ".pagedock-"+newID())
	defer os.RemoveAll(tmp)
	if err := os.CopyFS(tmp, os.DirFS(info.Root)); err != nil {
		return "", "", err
	}
	from := tmp
	if single {
		from = filepath.Join(tmp, info.Entry)
	}
	if err := os.Rename(from, full); err != nil {
		return "", "", err
	}
	hash, _, err := fingerprint(full)
	if err == nil {
		err = m.Update(func(l *library.Library) error {
			lp := l.Page(p.ID)
			if lp == nil {
				return library.ErrNotFound
			}
			lp.DropPath, lp.DropHash, lp.DropVersion = rel, hash, p.Current
			return nil
		})
	}
	if err != nil {
		_ = os.RemoveAll(full)
		return "", "", err
	}
	if zip != "" {
		if err := os.Rename(zip, filepath.Join(full, "."+filepath.Base(zip))); err != nil {
			return "", "", err
		}
	}
	if single {
		return filepath.Dir(full), filepath.Base(full), nil
	}
	return full, info.Entry, nil
}
