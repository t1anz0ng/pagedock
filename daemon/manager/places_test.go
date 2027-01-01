package manager

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// save writes a file as an agent does, tells PageDock, and returns what it answers about the page.
func save(t *testing.T, m *Manager, rel, text string) notifyPage {
	t.Helper()
	res := m.notify(write(t, vaultPath(m, rel), text)).(map[string]any)
	pages := res["pages"].([]notifyPage)
	if len(pages) != 1 || !res["ok"].(bool) {
		t.Fatalf("%s: %+v", rel, res)
	}
	return pages[0]
}

// saved checks where a save ends up, and that nothing stays at the path that was written.
func saved(t *testing.T, m *Manager, rel, text, now string) string {
	t.Helper()
	p := save(t, m, rel, "<p>"+text)
	if p.File != vaultPath(m, now) || !strings.Contains(read(t, p.File), text) || rel != now && there(vaultPath(m, rel)) {
		t.Fatalf("%s is at %s, want %s", rel, p.File, now)
	}
	want(t, p.Link, 200, text)
	return p.Link
}

func update(t *testing.T, m *Manager, fn func(*library.Library) error) {
	t.Helper()
	if err := m.Update(fn); err != nil {
		t.Fatal(err)
	}
	tidy(m)
}

// tree lists the categories and folders by their paths in the Vault.
func tree(m *Manager) string {
	l := m.snapshot()
	var out []string
	for _, p := range places(&l) {
		out = append(out, filepath.ToSlash(p))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func wantTree(t *testing.T, m *Manager, want string, pages int) {
	t.Helper()
	if got := tree(m); got != want || len(m.State().Pages) != pages {
		t.Fatalf("%q with %d pages, want %q with %d: %+v", got, len(m.State().Pages), want, pages, m.State().Pages)
	}
}

func at(m *Manager, rel string) string {
	l := m.snapshot()
	return placeAt(&l, filepath.FromSlash(rel))
}

func TestWritingToRenamedFolders(t *testing.T) {
	m, _ := open(t)
	link := saved(t, m, "Work/Reports/a.html", "one", "Work/Reports/a.html")
	work, reports := at(m, "Work"), at(m, "Work/Reports")
	rename := func(name string) {
		t.Helper()
		update(t, m, func(l *library.Library) error { return l.RenameCategory(work, name) })
	}
	rename("Job")
	if saved(t, m, "Work/Reports/a.html", "two", "Job/Reports/a.html") != link {
		t.Fatal("another page was updated")
	}
	saved(t, m, "Work/Reports/b.html", "b", "Job/Reports/b.html")
	saved(t, m, "work/c.html", "c", "Job/c.html")
	saved(t, m, "Work/New/d.html", "d", "Job/New/d.html")
	wantTree(t, m, "Job Job/New Job/Reports", 4)
	if there(vaultPath(m, "Work")) {
		t.Fatal("the old folder came back")
	}

	// Twice, and the folder inside on its own.
	update(t, m, func(l *library.Library) error { return l.UpdateFolder(reports, "Papers", work, "") })
	rename("Career")
	saved(t, m, "Work/Reports/a.html", "three", "Career/Papers/a.html")
	saved(t, m, "Work/Reports/e.html", "e", "Career/Papers/e.html")
	saved(t, m, "Job/Reports/f.html", "f", "Career/Papers/f.html")
	// A page that was written to the old folder is found there again.
	saved(t, m, "Work/Reports/e.html", "e two", "Career/Papers/e.html")
	wantTree(t, m, "Career Career/New Career/Papers", 6)

	// A file with the same name isn't replaced.
	saved(t, m, "Career/g.html", "first", "Career/g.html")
	saved(t, m, "Work/g.html", "second", "Career/g-2.html")
	if !strings.Contains(read(t, vaultPath(m, "Career/g.html")), "first") {
		t.Fatal("a file was replaced")
	}

	// Back again, also after PageDock was opened again.
	rename("Work")
	m = reopen(t, m)
	saved(t, m, "Work/h.html", "h", "Work/h.html")
	saved(t, m, "Career/i.html", "i", "Work/i.html")
	saved(t, m, "Work/Reports/j.html", "j", "Work/Papers/j.html")
	wantTree(t, m, "Work Work/New Work/Papers", 11)
}

func TestOldNameIsUsedAgain(t *testing.T) {
	m, _ := open(t)
	link := saved(t, m, "Work/Reports/a.html", "one", "Work/Reports/a.html")
	work := at(m, "Work")
	update(t, m, func(l *library.Library) error { return l.RenameCategory(work, "Job") })
	update(t, m, func(l *library.Library) error { _, err := l.AddCategory(newID(), "Work", "", ""); return err })
	saved(t, m, "Work/b.html", "b", "Work/b.html")
	saved(t, m, "Work/Reports/c.html", "c", "Work/Reports/c.html")
	if saved(t, m, "Work/Reports/a.html", "two", "Job/Reports/a.html") != link {
		t.Fatal("the page from before wasn't updated")
	}
	wantTree(t, m, "Job Job/Reports Work Work/Reports", 3)

	// By hand: a page that is moved to a folder with an old name makes that folder.
	update(t, m, func(l *library.Library) error { return l.RenameCategory(work, "Life") })
	move(t, m, "Life/Reports/a.html", "Job/a.html")
	saved(t, m, "Job/d.html", "d", "Job/d.html")
	wantTree(t, m, "Job Life Life/Reports Work Work/Reports", 4)

	// A folder that was deleted in PageDock leads nowhere.
	if err := m.Delete(func(l *library.Library) ([]string, error) { return l.DeleteCategory(at(m, "Job")) }); err != nil {
		t.Fatal(err)
	}
	saved(t, m, "Job/e.html", "e", "Job/e.html")
}

func TestFolderRenamedByHand(t *testing.T) {
	m, _ := open(t)
	link := saved(t, m, "Work/Reports/a.html", "same", "Work/Reports/a.html")
	saved(t, m, "Work/Old/a.html", "same", "Work/Old/a.html") // told apart by the folder only
	saved(t, m, "Work/b.html", "b", "Work/b.html")
	saved(t, m, "Home/c.html", "c", "Home/c.html")
	work := at(m, "Work")
	update(t, m, func(l *library.Library) error { l.Category(work).Color = "pink"; return nil })

	move(t, m, "Work", "Job")
	wantTree(t, m, "Home Job Job/Old Job/Reports", 4)
	if at(m, "Job") != work || m.State().Categories[0].Color != "pink" {
		t.Fatalf("%+v", m.State().Categories)
	}
	if saved(t, m, "Work/Reports/a.html", "two", "Job/Reports/a.html") != link {
		t.Fatal("another page was updated")
	}
	saved(t, m, "Work/Reports/d.html", "d", "Job/Reports/d.html")

	// A folder goes to another category, a category into another one, and a folder to the top.
	move(t, m, "Job/Reports", "Home/Papers")
	saved(t, m, "Work/Reports/e.html", "e", "Home/Papers/e.html")
	wantTree(t, m, "Home Home/Papers Job Job/Old", 6)
	move(t, m, "Job", "Home/Job")
	saved(t, m, "Work/f.html", "f", "Home/Job/f.html")
	saved(t, m, "Work/Old/g.html", "g", "Home/Job/Old/g.html")
	wantTree(t, m, "Home Home/Job Home/Job/Old Home/Papers", 8)
	move(t, m, "Home/Job", "Work")
	saved(t, m, "Job/h.html", "h", "Work/h.html")
	saved(t, m, "Work/Old/i.html", "i", "Work/Old/i.html")
	wantTree(t, m, "Home Home/Papers Work Work/Old", 10)
	if saved(t, m, "Work/Reports/a.html", "three", "Home/Papers/a.html") != link {
		t.Fatal("another page was updated")
	}
	tidy(m)
	if ids := scan(t, m); len(ids) != 0 {
		t.Fatalf("it isn't settled: %v", ids)
	}

	// A single page that is renamed by hand.
	move(t, m, "Work/b.html", "Work/z.html")
	saved(t, m, "Work/b.html", "b two", "Work/z.html")
	wantTree(t, m, "Home Home/Papers Work Work/Old", 10)
}

func TestPartOfAPageAtItsOldPath(t *testing.T) {
	m, _ := open(t)
	write(t, vaultPath(m, "Work/site/app.js"), "old script")
	write(t, vaultPath(m, "Work/site/style.css"), "style")
	link := save(t, m, "Work/site/index.html", "<title>Site</title><script src=app.js></script>").Link
	work := at(m, "Work")
	update(t, m, func(l *library.Library) error { return l.RenameCategory(work, "Job") })

	for file, text := range map[string]string{"app.js": "new script", "index.html": "<title>Site</title><p>new page"} {
		if p := save(t, m, "Work/site/"+file, text); p.File != vaultPath(m, "Job/site") || p.Link != link {
			t.Fatalf("%+v", p)
		}
		if there(vaultPath(m, "Work")) || read(t, vaultPath(m, "Job/site/"+file)) != text || read(t, vaultPath(m, "Job/site/style.css")) != "style" {
			t.Fatalf("%s isn't where the page is", file)
		}
	}
	want(t, link, 200, "new page")
	if list, _ := os.ReadDir(filepath.Join(m.dir, "Removed")); len(list) != 2 {
		t.Fatalf("%d replaced files were kept", len(list))
	}

	// Another page in a folder with that name isn't taken for a part of it.
	p := save(t, m, "Work/site/other.html", "<p>other")
	if p.Link == link || p.File != vaultPath(m, "other.html") {
		t.Fatalf("%+v", p)
	}
	want(t, p.Link, 200, "other")
	if len(m.State().Pages) != 2 {
		t.Fatalf("%+v", m.State().Pages)
	}
}
