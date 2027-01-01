package manager

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

func tea(kind string) string {
	return "export default function Tea() {\n  return <p>" + kind + "</p>;\n}"
}

// reactPage puts a converted page in the Vault and returns its id, its code and its index.html.
func reactPage(t *testing.T, m *Manager) (id, source, index string) {
	t.Helper()
	p := publish(t, m, Publish{HTML: tea("Oolong")})
	tidy(m)
	dir := vaultPath(m, m.Page(p.ID).DropPath)
	return p.ID, filepath.Join(dir, "source.tsx"), filepath.Join(dir, "index.html")
}

// matches checks that the Vault has the version as it is, that reading it again changes nothing, and how many versions there are.
func matches(t *testing.T, m *Manager, id string, version, versions int) {
	t.Helper()
	p := m.Page(id)
	if full := vaultPath(m, p.DropPath); !shows(full, m.versionDir(id, version), "index.html", true) {
		t.Fatal("the Vault has something else")
	}
	settled(t, m, id, versions)
}

func settled(t *testing.T, m *Manager, id string, versions int) {
	t.Helper()
	for range 2 {
		if ids := scan(t, m); len(ids) != 0 {
			t.Fatal("PageDock read what it wrote itself")
		}
		tidy(m)
	}
	if p := m.Page(id); len(p.Versions) != versions || len(m.State().Pages) != 1 || unread(vaultPath(m, p.DropPath), &p.Page) {
		t.Fatalf("%d versions, want %d", len(p.Versions), versions)
	}
}

func TestConvertedPageFollowsItsCode(t *testing.T) {
	m, home := open(t)
	id, source, index := reactPage(t, m)
	for _, kind := range []string{"Assam", "Sencha"} { // the second edit joins the version of the first
		write(t, source, tea(kind))
		scan(t, m)
		if !strings.Contains(read(t, index), kind) || read(t, source) != tea(kind) {
			t.Fatal("index.html is old")
		}
		want(t, m.Page(id).URL, 200, kind)
		matches(t, m, id, 2, 2)
	}

	// Code with a mistake keeps the last good page, and undoing the mistake is no change.
	good := read(t, index)
	write(t, source, "export default () => <p>Green<p>;")
	if _, problems, _ := m.Scan(context.Background(), "file", 0); len(problems) != 1 || read(t, index) != good {
		t.Fatal(problems)
	}
	want(t, m.Page(id).URL, 200, "Sencha")
	write(t, source, tea("Sencha"))
	ids := scan(t, m)
	if len(ids) != 0 || len(m.failed) != 0 {
		t.Fatal(ids, m.failed)
	}
	matches(t, m, id, 2, 2)

	// Edited while PageDock is closed.
	m.Close()
	write(t, source, tea("Hojicha"))
	m, err := Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	scan(t, m)
	if !strings.Contains(read(t, index), "Hojicha") {
		t.Fatal("index.html is old")
	}
	matches(t, m, id, 2, 2)
}

func TestConvertedPageAndOlderVersions(t *testing.T) {
	m, _ := open(t)
	id, source, index := reactPage(t, m)
	write(t, source, tea("Assam"))
	scan(t, m)
	if err := m.PatchPage(id, PagePatch{Version: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	// The code in the Vault is the person's, so it and the page made from it stay. ready has what is shown.
	matches(t, m, id, 2, 2)
	want(t, m.Page(id).URL, 200, "Oolong")
	if !strings.Contains(read(t, metaDir(m.vaultDir(), "ready", id, "index.html")), "Oolong") {
		t.Fatal("the shown version isn't in the Vault")
	}
	write(t, source, tea("Sencha"))
	scan(t, m)
	if !strings.Contains(read(t, index), "Sencha") {
		t.Fatal("index.html is old")
	}
	want(t, m.Page(id).URL, 200, "Sencha")
	matches(t, m, id, 3, 3)
}

func TestConvertedPageEditedByHandIsKept(t *testing.T) {
	m, _ := open(t)
	id, source, index := reactPage(t, m)
	made := read(t, index)
	mine := strings.Replace(made, "<title>Tea</title>", "<title>My tea</title>", 1)
	write(t, index, mine)
	scan(t, m)
	want(t, m.Page(id).URL, 200, "My tea")
	for _, kind := range []string{"Assam", "Sencha"} {
		write(t, source, tea(kind))
		scan(t, m)
		want(t, m.Page(id).URL, 200, kind)
		if read(t, index) != mine {
			t.Fatal("an edit by hand was replaced")
		}
		settled(t, m, id, 2)
	}
	if !strings.Contains(read(t, metaDir(m.vaultDir(), "ready", id, "index.html")), "Sencha") {
		t.Fatal("the shown page isn't in the Vault")
	}
	// Without the edit, it follows the code again.
	write(t, index, made)
	scan(t, m)
	if !strings.Contains(read(t, index), "Sencha") {
		t.Fatal("index.html is old")
	}
}

func TestConvertedPageAfterAnInterruption(t *testing.T) {
	m, home := open(t)
	id, source, index := reactPage(t, m)
	dir := filepath.Dir(index)
	write(t, source, tea("Assam"))
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	scan(t, m)
	want(t, m.Page(id).URL, 200, "Assam")
	if !strings.Contains(read(t, index), "Oolong") {
		t.Skip("this user may write anywhere")
	}
	m.Close()
	_ = os.Chmod(dir, 0o755)
	m, err := Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	scan(t, m)
	matches(t, m, id, 2, 2)

	// Stopped after the file was replaced, and before the library knew.
	if err := m.Update(func(l *library.Library) error { l.Page(id).DropHash = "before"; return nil }); err != nil {
		t.Fatal(err)
	}
	matches(t, m, id, 2, 2)
}

// Pages from 0.0.8 have no seal, and their index.html may be old already.
func TestConvertedPageFromAnOlderPageDock(t *testing.T) {
	m, _ := open(t)
	id, source, index := reactPage(t, m)
	unseal := func(file string) string {
		return regexp.MustCompile(`<meta name="pagedock:seal"[^>]*>\n`).ReplaceAllString(read(t, file), "")
	}
	stored := filepath.Join(m.versionDir(id, 1), "index.html")
	write(t, stored, unseal(stored))
	write(t, index, read(t, stored))
	if ingest.Sealed(index) || ingest.ReactSource(filepath.Dir(index)) == "" {
		t.Fatal("not like the older page")
	}
	hash, _, _ := fingerprint(filepath.Dir(index))
	_ = m.Update(func(l *library.Library) error { l.Page(id).DropHash = hash; return nil })

	// What 0.0.8 did with an edit: the library has the new page, and the Vault the old one.
	old := read(t, index)
	write(t, source, tea("Assam"))
	scan(t, m)
	stored = filepath.Join(m.versionDir(id, 2), "index.html")
	write(t, stored, unseal(stored))
	write(t, index, old)
	hash, _, _ = fingerprint(filepath.Dir(index))
	_ = m.Update(func(l *library.Library) error { l.Page(id).DropHash = hash; return nil })
	m.remade = nil // as after a start
	scan(t, m)
	matches(t, m, id, 2, 2)
	for _, kind := range []string{"Sencha", "Hojicha"} {
		write(t, source, tea(kind))
		scan(t, m)
		if !strings.Contains(read(t, index), kind) {
			t.Fatal("index.html is old")
		}
		matches(t, m, id, 2, 2)
	}
}
