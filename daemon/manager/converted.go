package manager

import (
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// A page that was made from React code has the code and the converted index.html in the Vault. When the code is
// edited there, the library converts it, and this file puts the new index.html beside the code.

// sameReact reports whether a changed item still holds exactly what its page shows. That happens when PageDock was
// stopped after it put the new index.html there, and isn't a new version.
func (m *Manager) sameReact(p *library.Page, it dropItem) bool {
	full := filepath.Join(m.vaultDir(), it.rel)
	return p.DropVersion == p.Current && ingest.ReactSource(full) != "" && shows(full, m.versionDir(p.ID, p.Current), p.CurrentVersion().Entry, true)
}

// renewConverted replaces the index.html of React pages whose code was edited in the Vault. The first time it looks
// at all pages, because PageDock may have been stopped, or have been older, when the code was edited. The caller holds scan.
func (m *Manager) renewConverted() {
	l := m.snapshot()
	if m.remade == nil {
		m.remade = map[string]bool{}
		for _, p := range l.Pages {
			m.remade[p.ID] = true
		}
	}
	for id := range m.remade {
		p := l.Page(id)
		if p == nil || p.DropPath == "" || p.DropVersion <= 0 || ingest.ReactSource(m.versionDir(id, p.DropVersion)) == "" {
			delete(m.remade, id)
			continue
		}
		full := filepath.Join(l.Settings.DropDir, p.DropPath)
		if !there(full) || unread(full, p) {
			continue // later
		}
		if err := m.renewIndex(&l, p, full); err != nil {
			log.Printf("updating the converted page of %s in the Vault: %v", p.DropPath, err)
			continue
		}
		delete(m.remade, id)
	}
}

// madeIndex reports whether PageDock made the index.html in the Vault. One that was edited by hand is never replaced.
func (m *Manager) madeIndex(p *library.Page, file string) bool {
	if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() {
		return false
	}
	if ingest.Sealed(file) {
		return true
	}
	// Pages from 0.0.8 have no seal. Versions that weren't read from the Vault are what PageDock wrote there.
	for _, v := range p.Versions {
		if !v.Dropped && sameFile(file, filepath.Join(m.versionDir(p.ID, v.Number), "index.html")) {
			return true
		}
	}
	return false
}

// renewIndex brings index.html in line with the code beside it. The version that was made from that code has it, also
// when the page shows another version.
func (m *Manager) renewIndex(l *library.Library, p *library.Page, full string) error {
	version := m.versionDir(p.ID, p.DropVersion)
	index, source := filepath.Join(full, "index.html"), ingest.ReactSource(version)
	if !sameFile(filepath.Join(full, source), filepath.Join(version, source)) || sameFile(index, filepath.Join(version, "index.html")) || !m.madeIndex(p, index) {
		return nil
	}
	// The file in the Vault is an earlier page, so this one was converted from the code and not edited by hand.
	if err := ingest.AddSeal(filepath.Join(version, "index.html")); err != nil {
		return err
	}
	// The result is put together beside the Vault's files first, which tells its fingerprint. An edit that
	// is saved in the meantime gives another one, so it is read as usual.
	tmp := metaDir(l.Settings.DropDir, "tmp", newID())
	defer os.RemoveAll(tmp)
	have, err := files(full)
	if err != nil {
		return err
	}
	put := func(from, rel string) error {
		to := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return copyFile(filepath.Join(from, rel), to)
	}
	for rel := range have {
		if err := put(full, rel); err != nil {
			return err
		}
	}
	if unread(tmp, p) {
		return errors.New("its files are changing")
	}
	want, err := files(version)
	if err != nil {
		return err
	}
	var fresh []string // index.html comes last, because it may load the others
	for rel := range want {
		if !have[rel] {
			fresh = append(fresh, rel)
		}
	}
	fresh = append(fresh, "index.html")
	if err := os.Remove(filepath.Join(tmp, "index.html")); err != nil {
		return err
	}
	for _, rel := range fresh {
		if err := put(version, rel); err != nil {
			return err
		}
	}
	hash, _, err := fingerprint(tmp)
	if err != nil {
		return err
	}
	if unread(full, p) {
		return errors.New("its files are changing")
	}
	for _, rel := range fresh {
		to := filepath.Join(full, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(tmp, rel), to); err != nil {
			return err
		}
	}
	return m.Update(func(l *library.Library) error {
		if lp := l.Page(p.ID); lp != nil && lp.DropPath == p.DropPath && lp.DropHash == p.DropHash {
			lp.DropHash = hash
		}
		return nil
	})
}
