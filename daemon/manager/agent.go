package manager

import (
	"fmt"
	"os"
	"path/filepath"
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
	if src := ingest.ReactSource(root); src != "" && entry == "index.html" {
		entry = src
		how += " It is a React component. PageDock makes index.html from it, so don't edit that one."
	}
	if p = m.Page(id); p.DropVersion != 0 && p.DropVersion != p.Current {
		from := p.CurrentVersion().Entry
		if src := ingest.ReactSource(p.Root); src != "" {
			from = src
		}
		how += fmt.Sprintf(" The page now shows version %d, which differs from that file. Start from the copy in %s, but don't edit the copy.", p.Current, filepath.Join(p.Root, from))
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

// handOver copies the version being served into the Vault and ties the page to that copy.
// A zip that the page came from is kept inside the new folder, hidden so that it isn't read again.
func (m *Manager) handOver(p *PageView, drop, zip string) (root, entry string, err error) {
	l := m.snapshot()
	lp := l.Page(p.ID)
	if lp == nil {
		return "", "", library.ErrNotFound
	}
	rel, hash, isNew, err := m.putFile(&l, lp)
	if err != nil {
		return "", "", err
	}
	full := filepath.Join(drop, rel)
	if zip != "" {
		if st, serr := os.Stat(full); serr == nil && !st.IsDir() { // the zip needs a folder to stay in
			dir := strings.TrimSuffix(rel, filepath.Ext(rel))
			if err := os.Mkdir(filepath.Join(drop, dir), 0o755); err != nil {
				return "", "", err
			}
			if err := os.Rename(full, filepath.Join(drop, dir, "index.html")); err != nil {
				return "", "", err
			}
			rel, full = dir, filepath.Join(drop, dir)
			if hash, _, err = fingerprint(full); err != nil {
				return "", "", err
			}
		}
	}
	err = m.Update(func(l *library.Library) error {
		lp := l.Page(p.ID)
		if lp == nil {
			return library.ErrNotFound
		}
		old := lp.DropPath
		defer func() { former(lp, old) }()
		lp.DropPath, lp.DropHash, lp.DropVersion, lp.DropOwn, lp.DropMove = rel, hash, p.Current, zip == "", false
		return nil
	})
	if err != nil {
		if isNew {
			_ = os.RemoveAll(full)
		}
		return "", "", err
	}
	if zip != "" {
		if err := os.Rename(zip, filepath.Join(full, "."+filepath.Base(zip))); err != nil {
			return "", "", err
		}
	}
	if st, err := os.Stat(full); err != nil {
		return "", "", err
	} else if !st.IsDir() {
		return filepath.Dir(full), filepath.Base(full), nil
	}
	return full, p.CurrentVersion().Entry, nil
}
