package manager

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// note copies a page for an agent and returns the text and the file it names.
func note(t *testing.T, m *Manager, id string) (text, file string) {
	t.Helper()
	text, err := m.AgentNote(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(text, "\n") {
		if f, ok := strings.CutPrefix(line, "File: "); ok {
			file = f
		}
	}
	p := m.Page(id)
	if !exists(file) || !strings.Contains(text, "Title: "+p.Name+"\nLink: "+p.Link+"\n") {
		t.Fatalf("%q", text)
	}
	return text, file
}

func scan(t *testing.T, m *Manager) []string {
	t.Helper()
	ids, problems, _ := m.Scan(context.Background(), "file", 0)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return ids
}

// edited saves to the file that the note names and checks that this page, and only it, changed.
func edited(t *testing.T, m *Manager, id, file string) {
	t.Helper()
	if ids := scan(t, m); len(ids) != 0 {
		t.Fatalf("copying alone published %v", ids)
	}
	pages := len(m.State().Pages)
	versions := len(m.Page(id).Versions)
	write(t, file, "<title>x</title><p>edited by an agent")
	if ids := scan(t, m); len(ids) != 1 || ids[0] != id {
		t.Fatalf("saving %s updated %v, want %s", file, ids, id)
	}
	p := m.Page(id)
	want(t, p.URL, 200, "edited by an agent")
	if len(m.State().Pages) != pages || len(p.Versions) != versions+1 {
		t.Fatalf("%d pages, %d versions", len(m.State().Pages), len(p.Versions))
	}
	if _, again := note(t, m, id); again != file {
		t.Fatalf("the file moved from %s to %s", file, again)
	}
}

func TestAgentNoteForPastedPage(t *testing.T) {
	m, home := open(t)
	err := m.Update(func(l *library.Library) error {
		_, _ = l.AddCategory("c1", "Work", "", "")
		_, err := l.AddFolder("f1", "Q1 plans", "c1", "")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	p := publish(t, m, Publish{HTML: "<title>销售 报告</title><p>first", CategoryID: "c1", FolderID: "f1"})
	_, file := note(t, m, p.ID)
	if file != filepath.Join(home, "PageDock", "Work", "Q1 plans", "销售-报告.html") {
		t.Fatal(file)
	}
	// The edit comes right after the page was added, and must still leave the original version alone.
	edited(t, m, p.ID, file)
	if p = m.Page(p.ID); p.Name != "销售 报告" || p.FolderID != "f1" {
		t.Fatalf("%+v", p)
	}

	// Going back to an older version leaves the newer one in the file.
	if err := m.PatchPage(p.ID, PagePatch{Version: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	if text, _ := note(t, m, p.ID); !strings.Contains(text, "shows version 1") || !strings.Contains(text, filepath.Join(m.Page(p.ID).Root, "index.html")) {
		t.Fatal(text)
	}

	// When the file is gone, the version on show is put back.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	text, file := note(t, m, p.ID)
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "first") || strings.Contains(text, "shows version") {
		t.Fatalf("%s\n%s", text, data)
	}
}

func TestAgentNoteForImportedFolders(t *testing.T) {
	m, home := open(t)
	// A name that is taken, main files with other names, and a category that the scan would skip.
	write(t, filepath.Join(home, "PageDock", "page.html"), "<p>taken")
	scan(t, m)
	if err := m.Update(func(l *library.Library) error { _, err := l.AddCategory("c1", ".hidden/x", "", ""); return err }); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "src", "start.html"), "<title>Page</title><script src=a.js></script>")
	write(t, filepath.Join(home, "src", "a.js"), "app()")
	p := publish(t, m, Publish{Path: filepath.Join(home, "src"), CategoryID: "c1"})
	_, file := note(t, m, p.ID)
	if file != filepath.Join(home, "PageDock", "page-2", "start.html") {
		t.Fatal(file)
	}
	edited(t, m, p.ID, file)
	want(t, p.URL+"a.js", 200, "app()")

	p = publish(t, m, Publish{Path: write(t, filepath.Join(home, "logo.svg"), "<svg><title>Logo</title></svg>")})
	_, file = note(t, m, p.ID)
	edited(t, m, p.ID, file)
}

func TestAgentNoteForDroppedPages(t *testing.T) {
	m, home := open(t)
	drop := filepath.Join(home, "PageDock")
	one := write(t, filepath.Join(drop, "one.html"), "<p>one")
	app := filepath.Join(drop, "app")
	write(t, filepath.Join(app, "package.json"), "{}")
	write(t, filepath.Join(app, "index.html"), "<p>template")
	built := write(t, filepath.Join(app, "dist", "index.html"), "<p>built")
	zipped := filepath.Join(drop, "zipped.zip")
	f, err := os.Create(zipped)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, _ := z.Create("site/index.html")
	_, _ = w.Write([]byte("<p>zipped"))
	_ = z.Close()
	_ = f.Close()
	scan(t, m)
	ids := map[string]string{}
	for _, p := range m.State().Pages {
		ids[p.DropPath] = p.ID
	}

	if _, file := note(t, m, ids["one.html"]); file != one {
		t.Fatal(file)
	}
	if text, file := note(t, m, ids["app"]); file != built || !strings.Contains(text, "change the source in "+app) {
		t.Fatal(text)
	}
	_, file := note(t, m, ids["zipped.zip"])
	if file != filepath.Join(drop, "zipped", "index.html") || exists(zipped) || !exists(filepath.Join(drop, "zipped", ".zipped.zip")) {
		t.Fatal(file)
	}
	if ids := scan(t, m); len(ids) != 0 || len(m.State().Pages) != 3 {
		t.Fatalf("%v, %d pages", ids, len(m.State().Pages))
	}
	write(t, file, "<p>edited")
	scan(t, m)
	want(t, m.Page(ids["zipped.zip"]).URL, 200, "edited")
}

func TestAgentNoteForLinkedFolder(t *testing.T) {
	m, home := open(t)
	index := write(t, filepath.Join(home, "site", "index.html"), "<p>one")
	p := publish(t, m, Publish{Path: filepath.Dir(index), Link: true})
	text, file := note(t, m, p.ID)
	if file != index || !strings.Contains(text, "reloaded") {
		t.Fatal(text)
	}
	write(t, file, "<p>two")
	want(t, p.URL, 200, "two")
	if list, _ := os.ReadDir(filepath.Join(home, "PageDock")); len(list) != 0 {
		t.Fatalf("%v", list)
	}
}
