package manager

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// move renames an item in the Vault by hand, and reads the Vault again.
func move(t *testing.T, m *Manager, from, to string) {
	t.Helper()
	drop := m.State().Settings.DropDir
	to = filepath.Join(drop, to)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(drop, from), to); err != nil {
		t.Fatal(err)
	}
	scan(t, m)
}

func TestMovedByHandStaysTheSamePage(t *testing.T) {
	m, _ := open(t)
	drop := m.State().Settings.DropDir
	write(t, filepath.Join(drop, "Work", "sales.html"), "<title>Sales</title><p>one")
	write(t, filepath.Join(drop, "Work", "site", "main.html"), "<title>Site</title><p>main")
	scan(t, m)
	if n := len(m.State().Pages); n != 2 {
		t.Fatalf("%d pages", n)
	}
	id := m.State().Pages[0].ID
	if err := m.PatchPage(id, PagePatch{Name: ptr("My title")}); err != nil {
		t.Fatal(err)
	}
	check := func(drop, path string) {
		t.Helper()
		p := m.Page(id)
		if p == nil || p.DropPath != drop || p.Path != path || p.Name != "My title" || len(p.Versions) != 1 || len(m.State().Pages) != 2 {
			t.Fatalf("%+v", m.State().Pages)
		}
		want(t, p.Link, 200, "one")
	}
	move(t, m, "Work/sales.html", "Work/q3.html")
	check("Work/q3.html", "/work/my-title")
	move(t, m, "Work/q3.html", "Work/Q3.html") // only upper and lower case
	check("Work/Q3.html", "/work/my-title")
	move(t, m, "Work/Q3.html", "Home/Money/q3.html")
	check("Home/Money/q3.html", "/home/money/my-title")
	move(t, m, "Home/Money/q3.html", "q3.html")
	check("q3.html", "/inbox/my-title")

	// An edit at the new path is a change to the same page.
	write(t, filepath.Join(drop, "q3.html"), "<title>Sales</title><p>one and two")
	scan(t, m)
	check("q3.html", "/inbox/my-title")
	want(t, m.Page(id).Link, 200, "two")
}

func TestMovedFolderWithoutIndex(t *testing.T) {
	m, home := open(t)
	p := publish(t, m, Publish{Path: filepath.Dir(write(t, filepath.Join(home, "src", "main.html"), "<title>Site</title><p>main"))})
	write(t, filepath.Join(home, "src2", "main.html"), "<p>x")
	if _, err := m.AgentNote(p.ID); err != nil { // puts it in the Vault as a folder or file
		t.Fatal(err)
	}
	from := m.Page(p.ID).DropPath
	move(t, m, from, filepath.Join("Work", "moved"+filepath.Ext(from)))
	s := m.State()
	if len(s.Pages) != 1 || s.Pages[0].Path != "/work/site" {
		t.Fatalf("from %s: %+v", from, s.Pages)
	}
}

func TestSameContentIsNotMixedUp(t *testing.T) {
	m, _ := open(t)
	drop := m.State().Settings.DropDir
	a := write(t, filepath.Join(drop, "a.html"), "<p>same")
	b := write(t, filepath.Join(drop, "b.html"), "<p>same")
	scan(t, m)
	// A copy beside the original is a page of its own.
	write(t, filepath.Join(drop, "c.html"), "<p>same")
	scan(t, m)
	if n := len(m.State().Pages); n != 3 {
		t.Fatalf("%d pages", n)
	}
	// Nobody can tell which of two lost files this was, so both pages stay as they are.
	_, _ = os.Remove(a), os.Remove(b)
	write(t, filepath.Join(drop, "d.html"), "<p>same")
	scan(t, m)
	s := m.State()
	if len(s.Pages) != 4 {
		t.Fatalf("%+v", s.Pages)
	}
	for _, p := range s.Pages {
		if p.Missing {
			t.Fatalf("%s lost its content", p.DropPath)
		}
	}
}

func tidy(m *Manager) { m.updateVault(context.Background()) }

func vaultPath(m *Manager, rel string) string { return filepath.Join(m.vaultDir(), rel) }

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// quiet checks that what PageDock does in the Vault itself doesn't look like the work of an agent or the person.
func quiet(t *testing.T, m *Manager, versions int) {
	t.Helper()
	if ids := scan(t, m); len(ids) != 0 {
		t.Fatalf("a scan published %v", ids)
	}
	for _, a := range m.Activities() {
		if a.Kind != "server" {
			t.Fatalf("activity %+v", a)
		}
	}
	n := 0
	for _, p := range m.State().Pages {
		n += len(p.Versions)
	}
	if n != versions {
		t.Fatalf("%d versions, want %d", n, versions)
	}
	if s := m.State(); s.Import != nil {
		t.Fatalf("import %+v", s.Import)
	}
}

// older turns the library into one from before the Vault, in which no page has a file there, and opens it again.
func older(t *testing.T, m *Manager, home string) *Manager {
	t.Helper()
	m.Close()
	l := m.snapshot()
	l.Vault, l.VaultNews = 0, false
	for i := range l.Pages {
		untie(&l.Pages[i])
	}
	if err := m.save(l); err != nil {
		t.Fatal(err)
	}
	return openAgain(t, m, home)
}

func openAgain(t *testing.T, m *Manager, home string) *Manager {
	t.Helper()
	m.Close()
	n, err := Open(m.dir, home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	return n
}

func sample(t *testing.T, m *Manager, home string) (cat string) {
	t.Helper()
	if err := m.Update(func(l *library.Library) error {
		c, err := l.AddCategory("workwork", "Design/UX", "star.fill", "pink")
		if err != nil {
			return err
		}
		c.Emoji = "🎨"
		_, err = l.AddFolder("reports1", "Reports", c.ID, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	publish(t, m, Publish{HTML: "<title>Sales</title><p>sales", CategoryID: "workwork", FolderID: "reports1", Tags: []string{"money"}})
	write(t, filepath.Join(home, "src", "site", "index.html"), "<title>Site</title><script src=a.js></script>")
	write(t, filepath.Join(home, "src", "site", "a.js"), "var a = 1")
	publish(t, m, Publish{Path: filepath.Join(home, "src", "site")})
	publish(t, m, Publish{HTML: "<title>Sales</title><p>other sales"})
	return "workwork"
}

func TestUpgradePutsPagesInTheVault(t *testing.T) {
	m, home := open(t)
	sample(t, m, home)
	linked := publish(t, m, Publish{Path: filepath.Join(home, "src", "site"), Link: true})
	m = older(t, m, home)
	if v := m.State().Vault; v.Pending != 3 || v.News {
		t.Fatalf("%+v", v)
	}
	tidy(m)
	for rel, text := range map[string]string{"Design-UX/Reports/sales.html": "<p>sales", "site/a.js": "var a", "sales.html": "other sales"} {
		if !strings.Contains(read(t, vaultPath(m, rel)), text) {
			t.Fatalf("%s", rel)
		}
	}
	s := m.State()
	if s.Vault.Pending != 0 || !s.Vault.News || s.Vault.Error != "" {
		t.Fatalf("%+v", s.Vault)
	}
	for _, p := range s.Pages {
		if !exists(m.versionDir(p.ID, 1)) && p.ID != linked.ID || (p.DropPath == "") != (p.ID == linked.ID) {
			t.Fatalf("%+v", p)
		}
	}
	quiet(t, m, 4)
	if err := m.PatchSettings(SettingsPatch{VaultSeen: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	before := read(t, metaDir(m.vaultDir(), "vault.json"))
	m = openAgain(t, m, home)
	tidy(m)
	quiet(t, m, 4)
	if m.State().Vault.News || read(t, metaDir(m.vaultDir(), "vault.json")) != before {
		t.Fatal("the second start changed something")
	}
}

func TestInterruptedUpgradeContinues(t *testing.T) {
	for _, scanFirst := range []bool{false, true} {
		m, home := open(t)
		sample(t, m, home)
		tidy(m)
		// As if PageDock was killed after it placed the files, and before it saved the library.
		m = older(t, m, home)
		write(t, metaDir(m.vaultDir(), "tmp", "half", "index.html"), "<p>ha")
		if scanFirst {
			m.Scan(context.Background(), "file", 0)
		}
		tidy(m)
		quiet(t, m, 3)
		list, _ := os.ReadDir(m.vaultDir())
		if len(list) != 4 || len(m.State().Pages) != 3 || m.State().Vault.Pending != 0 || exists(metaDir(m.vaultDir(), "tmp")) {
			t.Fatalf("%v %+v", list, m.State().Vault)
		}
	}
}

func TestVaultWithoutWriteAccess(t *testing.T) {
	m, home := open(t)
	sample(t, m, home)
	m = older(t, m, home)
	if err := os.Chmod(m.vaultDir(), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(m.vaultDir(), 0o755) })
	tidy(m)
	s := m.State()
	if s.Vault.Pending != 3 || s.Vault.Error == "" || s.Vault.News {
		t.Fatalf("%+v", s.Vault)
	}
	for _, p := range s.Pages {
		if p.Missing {
			t.Fatal("a page is gone")
		}
		want(t, p.Link, 200, "<title>")
	}
	_ = os.Chmod(m.vaultDir(), 0o755)
	m.RetryVault()
	tidy(m)
	if v := m.State().Vault; v.Pending != 0 || v.Error != "" || !v.News {
		t.Fatalf("%+v", v)
	}
	quiet(t, m, 3)
}

func TestFilingMovesTheFile(t *testing.T) {
	m, _ := open(t)
	old := write(t, vaultPath(m, "Work/report.html"), "<title>Report</title><p>one")
	write(t, vaultPath(m, "Work/saved.html"), "<title>Saved</title><img src=saved_files/a.png>")
	write(t, vaultPath(m, "Work/saved_files/a.png"), "png")
	write(t, vaultPath(m, "report.html"), "<title>Another</title>")
	scan(t, m)
	ids := map[string]string{}
	for _, p := range m.State().Pages {
		ids[p.DropPath] = p.ID
	}
	id, side := ids["Work/report.html"], ids["Work/saved.html"]
	for _, i := range []string{id, side} {
		if err := m.PatchPage(i, PagePatch{CategoryID: ptr("")}); err != nil {
			t.Fatal(err)
		}
	}
	tidy(m)
	if p := m.Page(id); p.DropPath != "report-2.html" || exists(old) || read(t, vaultPath(m, "report-2.html")) == "" {
		t.Fatalf("%+v", p)
	}
	if p := m.Page(side); p.DropPath != "saved.html" || !exists(vaultPath(m, "saved_files/a.png")) || exists(vaultPath(m, "Work/saved_files")) {
		t.Fatalf("%+v", p)
	}
	if !exists(vaultPath(m, "Work")) {
		t.Fatal("the folder of a category that still exists was removed")
	}
	if ids := scan(t, m); len(ids) != 0 {
		t.Fatalf("moving published %v", ids)
	}

	// An agent that saves to the old path updates the same page, where it is now.
	write(t, old, "<title>Report</title><p>two")
	res := m.notify(old).(map[string]any)["pages"].([]notifyPage)
	if len(res) != 1 || res[0].File != vaultPath(m, "report-2.html") || len(m.State().Pages) != 3 || exists(old) {
		t.Fatalf("%+v", res)
	}
	want(t, m.Page(id).Link, 200, "two")
	if !strings.Contains(read(t, res[0].File), "two") {
		t.Fatal("the file wasn't replaced")
	}

	// Renaming a category renames its folder, also when only upper and lower case change.
	cat := m.State().Categories[0].ID
	if err := m.PatchPage(id, PagePatch{CategoryID: &cat}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Job", "JOB"} {
		if err := m.Update(func(l *library.Library) error { return l.RenameCategory(cat, name) }); err != nil {
			t.Fatal(err)
		}
		tidy(m)
		list, _ := os.ReadDir(m.vaultDir())
		if p := m.Page(id); p.DropPath != name+"/report-2.html" || !slices.ContainsFunc(list, func(e os.DirEntry) bool { return e.Name() == name }) {
			t.Fatalf("%s %v", p.DropPath, list)
		}
	}
	scan(t, m)
	if s := m.State(); len(s.Pages) != 3 || len(s.Categories) != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestDeletedByHand(t *testing.T) {
	m, home := open(t)
	sample(t, m, home)
	tidy(m)
	p := m.State().Pages[0]
	if p.File != vaultPath(m, p.DropPath) || !exists(p.File) { // not the library's own copy
		t.Fatalf("%q", p.File)
	}
	if err := os.Remove(vaultPath(m, p.DropPath)); err != nil {
		t.Fatal(err)
	}
	scan(t, m)
	tidy(m)
	if got := m.Page(p.ID); got == nil || !got.NotInVault || got.File != "" || exists(vaultPath(m, p.DropPath)) {
		t.Fatalf("%+v", got)
	}
	want(t, p.Link, 200, "sales")
	if err := m.PutBack(p.ID); err != nil {
		t.Fatal(err)
	}
	if got := m.Page(p.ID); got.NotInVault || got.DropPath != p.DropPath {
		t.Fatalf("%+v", got)
	}
	quiet(t, m, 3)

	// The whole Vault is away. Nothing counts as deleted, and nothing is written in its place.
	away := m.vaultDir() + "-away"
	if err := os.Rename(m.vaultDir(), away); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	s := m.State()
	if !s.Vault.Gone || s.Pages[0].NotInVault || s.Pages[0].File != "" || exists(m.vaultDir()) {
		t.Fatalf("%+v", s.Vault)
	}
	if err := os.Rename(away, m.vaultDir()); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	if s = m.State(); s.Vault.Gone {
		t.Fatal("still gone")
	}
	quiet(t, m, 3)
}

func TestCopiedVaultOnAnotherMac(t *testing.T) {
	m, home := open(t)
	sample(t, m, home)
	// A page that an agent wrote twice, and that shows its first version again.
	file := write(t, vaultPath(m, "notes.html"), "<title>Notes</title><p>first")
	scan(t, m)
	id := m.State().Pages[3].ID
	if err := m.Update(func(l *library.Library) error { // the two saves are far apart
		l.Page(id).Versions[0].CreatedAt = l.Page(id).Versions[0].CreatedAt.Add(-time.Hour)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write(t, file, "<title>Notes</title><p>second")
	scan(t, m)
	if err := m.PatchPage(id, PagePatch{Version: ptr(1), Notes: ptr("keep"), Favorite: ptr(true), Name: ptr("My notes")}); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	if !strings.Contains(read(t, file), "second") {
		t.Fatal("a file that an agent wrote was replaced")
	}

	home2 := t.TempDir()
	if err := os.CopyFS(filepath.Join(home2, "PageDock"), os.DirFS(m.vaultDir())); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(filepath.Join(home2, "data"), home2)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	scan(t, m2)
	tidy(m2)
	s := m2.State()
	if len(s.Pages) != 4 || len(s.Categories) != 1 || s.Categories[0].Name != "Design/UX" || s.Categories[0].Color != "pink" || s.Categories[0].Emoji != "🎨" || len(s.Folders) != 1 {
		t.Fatalf("%+v", s)
	}
	for _, p := range m.State().Pages {
		q := m2.Page(p.ID)
		if q == nil || q.Name != p.Name || q.Path != p.Path || q.Notes != p.Notes || q.Favorite != p.Favorite || !q.CreatedAt.Equal(p.CreatedAt) || !slices.Equal(q.Tags, p.Tags) || q.DropPath != p.DropPath {
			t.Fatalf("%+v\n%+v", p, q)
		}
	}
	want(t, m2.Page(id).Link, 200, "first")
	if text, _ := note(t, m2, id); !strings.Contains(text, "differs from that file") {
		t.Fatal(text)
	}
	if ids := scan(t, m2); len(ids) != 0 {
		t.Fatalf("published again: %v", ids)
	}
}

func TestVaultListIsNotTrusted(t *testing.T) {
	m, _ := open(t)
	write(t, vaultPath(m, "a.html"), "<title>A</title>")
	write(t, metaDir(m.vaultDir(), "vault.json"), `{"format":1,"pages":[{"id":"../../escape","path":"a.html","ready":true},{"id":"goodgood","path":"../b.html"}]}`)
	scan(t, m)
	tidy(m)
	if s := m.State(); len(s.Pages) != 1 || !pageID.MatchString(s.Pages[0].ID) || s.Pages[0].Name != "A" {
		t.Fatalf("%+v", s.Pages)
	}
}

func TestChangeVault(t *testing.T) {
	m, home := open(t)
	sample(t, m, home)
	tidy(m)
	first, second := m.vaultDir(), filepath.Join(home, "Other")
	write(t, filepath.Join(second, "sales.html"), "<title>Theirs</title>") // a file that was there before
	if err := m.PatchSettings(SettingsPatch{DropDir: ptr(second + "/")}); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	if ids := scan(t, m); len(ids) != 1 {
		t.Fatalf("read %v, want the file that was there", ids)
	}
	s := m.State()
	if len(s.Pages) != 4 || !exists(filepath.Join(first, "sales.html")) || !strings.Contains(read(t, filepath.Join(second, "sales.html")), "Theirs") || !strings.Contains(read(t, filepath.Join(second, "sales-2.html")), "other sales") {
		t.Fatalf("%+v", s.Pages)
	}
	// Back again, after one page changed: its untouched old copy makes way.
	write(t, filepath.Join(second, "sales-2.html"), "<title>Sales</title><p>newer")
	scan(t, m)
	tidy(m)
	if err := m.PatchSettings(SettingsPatch{DropDir: &first}); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	scan(t, m)
	s = m.State()
	if len(s.Pages) != 4 || s.Vault.Pending != 0 {
		t.Fatalf("%+v", s.Pages)
	}
	for _, p := range s.Pages {
		if p.NotInVault {
			t.Fatalf("%+v", p)
		}
	}
	if b := read(t, filepath.Join(first, "sales.html")); !strings.Contains(b, "newer") {
		t.Fatalf("the old copy stayed: %s", b)
	}
	// A folder that can't be written leaves everything as it was.
	locked := filepath.Join(home, "Locked")
	if err := os.Mkdir(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := m.PatchSettings(SettingsPatch{DropDir: &locked}); err == nil || m.vaultDir() != first {
		t.Fatalf("%v %s", err, m.vaultDir())
	}
}

func TestOwnFilesFollowTheShownVersion(t *testing.T) {
	m, home := open(t)
	p := publish(t, m, Publish{HTML: "<title>Plan</title><p>one"})
	tidy(m)
	publish(t, m, Publish{PageID: p.ID, HTML: "<title>Plan</title><p>two"})
	tidy(m)
	if !strings.Contains(read(t, vaultPath(m, "plan.html")), "two") {
		t.Fatal("the file is old")
	}
	write(t, filepath.Join(home, "src", "index.html"), "<title>Plan</title><script src=a.js></script>")
	write(t, filepath.Join(home, "src", "a.js"), "1")
	publish(t, m, Publish{PageID: p.ID, Path: filepath.Join(home, "src")}) // a file becomes a folder
	tidy(m)
	if got := m.Page(p.ID); got.DropPath != "plan" || !exists(vaultPath(m, "plan/a.js")) || exists(vaultPath(m, "plan.html")) {
		t.Fatalf("%+v", got)
	}
	quiet(t, m, 3)
	if err := m.PatchPage(p.ID, PagePatch{Version: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	quiet(t, m, 3)
	if got := m.Page(p.ID); !strings.Contains(read(t, vaultPath(m, got.DropPath)), "one") || len(m.State().Pages) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestAgentBringsAnArtifactThatIsInTheVault(t *testing.T) {
	m, _ := open(t)
	url := "https://claude.ai/code/artifact/0000"
	p := publish(t, m, Publish{HTML: "<title>Art</title><p>from the cache", SourceURL: url})
	tidy(m)
	write(t, vaultPath(m, "Work/art.html"), `<title>Art</title><meta name="pagedock:source-url" content="`+url+`"><p>from the agent`)
	scan(t, m)
	tidy(m)
	if s := m.State(); len(s.Pages) != 1 || s.Pages[0].ID != p.ID || s.Pages[0].DropPath != "Work/art.html" || exists(vaultPath(m, "art.html")) {
		t.Fatalf("%+v", s.Pages)
	}
}

// lost has a page that an agent wrote under a name of its own, in a Vault that was moved away.
func lost(t *testing.T) (m *Manager, id, away string) {
	t.Helper()
	m, home := open(t)
	sample(t, m, home)
	write(t, vaultPath(m, "Work/q3.html"), "<title>Quarter</title><p>quarter")
	write(t, vaultPath(m, "Work/app/index.html"), "<title>App</title>")
	scan(t, m)
	tidy(m)
	for _, p := range m.State().Pages {
		if p.Name == "Quarter" {
			id = p.ID
		}
	}
	away = filepath.Join(home, "Moved")
	if err := os.Rename(m.vaultDir(), away); err != nil {
		t.Fatal(err)
	}
	return m, id, away
}

func TestCreateMissingVaultAgain(t *testing.T) {
	m, id, _ := lost(t)
	m = openAgain(t, m, m.home)
	tidy(m)
	if v := m.State().Vault; !v.Gone || !v.Create || exists(m.vaultDir()) {
		t.Fatalf("%+v", v)
	}
	if err := m.CreateVault(); err != nil {
		t.Fatal(err)
	}
	// An agent saves to the path it knows, before and after the page has a file again.
	for _, text := range []string{"again", "once more"} {
		write(t, vaultPath(m, "Work/q3.html"), "<title>Quarter</title><p>"+text)
		scan(t, m)
		tidy(m)
		s := m.State()
		if len(s.Pages) != 5 || s.Vault.Gone || s.Vault.Pending != 0 || slices.ContainsFunc(s.Pages, func(p PageView) bool { return p.NotInVault }) {
			t.Fatalf("%+v %+v", s.Vault, s.Pages)
		}
		want(t, m.Page(id).Link, 200, text)
	}

	// Without its parent folder, the disk may be away.
	m2, _, _ := lost(t)
	if err := m2.Update(func(l *library.Library) error {
		l.Settings.DropDir = filepath.Join(m2.home, "disk", "Vault")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if v := m2.State().Vault; !v.Gone || v.Create || m2.CreateVault() == nil {
		t.Fatalf("%+v", v)
	}
}

func TestCreatedVaultRemembersOldPaths(t *testing.T) {
	m, id, _ := lost(t)
	if err := m.CreateVault(); err != nil {
		t.Fatal(err)
	}
	write(t, vaultPath(m, "Work/q3_files/a.png"), "png") // the earlier name isn't free
	tidy(m)
	if p := m.Page(id); p.DropPath != "Work/quarter.html" {
		t.Fatalf("%+v", p)
	}
	write(t, vaultPath(m, "Work/q3.html"), "<title>Quarter</title><p>from the agent")
	scan(t, m)
	tidy(m)
	want(t, m.Page(id).Link, 200, "from the agent")
	if n := len(m.State().Pages); n != 5 {
		t.Fatalf("%d pages", n)
	}
}

func TestChooseWhereTheVaultWasMoved(t *testing.T) {
	for _, copied := range []bool{false, true} {
		m, id, away := lost(t)
		if copied { // the times of the files differ
			to := away + "-copy"
			if err := os.CopyFS(to, os.DirFS(away)); err != nil {
				t.Fatal(err)
			}
			away = to
		}
		write(t, filepath.Join(away, "Work", "q3.html"), "<title>Quarter</title><p>edited there")
		if err := m.PatchSettings(SettingsPatch{DropDir: &away}); err != nil {
			t.Fatal(err)
		}
		if ids := scan(t, m); len(ids) != 1 || ids[0] != id {
			t.Fatalf("read %v, want only the edited page", ids)
		}
		tidy(m)
		if s := m.State(); len(s.Pages) != 5 || s.Vault != (VaultState{}) || m.Page(id).DropPath != "Work/q3.html" {
			t.Fatalf("%+v %+v", s.Vault, s.Pages)
		}
		want(t, m.Page(id).Link, 200, "edited there")
	}
}

func TestFilesKeepTheirNames(t *testing.T) {
	m, _ := open(t)
	title := "<title>波 干涉 (test)</title><p>"
	write(t, vaultPath(m, "物理/波.html"), title+"one")
	write(t, vaultPath(m, "物理/Old.HTM"), "<title>Something else</title>")
	write(t, vaultPath(m, "物理/app/index.html"), "<title>Only one file</title>")
	write(t, vaultPath(m, "物理/refiled.html"), "<title>Goes to the Inbox</title>")
	scan(t, m)
	tidy(m)
	ids := map[string]string{}
	for _, p := range m.State().Pages {
		ids[p.DropPath] = p.ID
	}
	check := func() {
		t.Helper()
		if ids := scan(t, m); len(ids) != 0 {
			t.Fatalf("published %v", ids)
		}
		s := m.State()
		if len(s.Pages) != 4 || s.Vault.Gone || s.Vault.Pending != 0 {
			t.Fatalf("%+v", s.Vault)
		}
		for rel, id := range ids {
			if p := m.Page(id); p.DropPath != rel || p.NotInVault || len(p.Versions) != 1 || len(p.DropFormer) > 1 {
				t.Errorf("%s: %+v", rel, p)
			}
		}
	}
	// One file is put back.
	id := ids["物理/波.html"]
	if err := os.Remove(vaultPath(m, "物理/波.html")); err != nil {
		t.Fatal(err)
	}
	if err := m.PutBack(id); err != nil {
		t.Fatal(err)
	}
	check()

	// The whole folder is made again. A page that is filed elsewhere while it is away goes to its new place.
	if err := os.RemoveAll(m.vaultDir()); err != nil {
		t.Fatal(err)
	}
	refiled := ids["物理/refiled.html"]
	if err := m.PatchPage(refiled, PagePatch{CategoryID: ptr("")}); err != nil {
		t.Fatal(err)
	}
	delete(ids, "物理/refiled.html")
	ids["refiled.html"] = refiled
	if err := m.CreateVault(); err != nil {
		t.Fatal(err)
	}
	tidy(m)
	check()

	// Stopped after the files were placed, and before the library knew.
	if err := m.Update(func(l *library.Library) error {
		for i := range l.Pages {
			untie(&l.Pages[i])
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check()

	// An agent that saves to the path it knows still updates the page.
	write(t, vaultPath(m, "物理/波.html"), title+"two")
	write(t, vaultPath(m, "物理/refiled.html"), "<title>Goes to the Inbox</title><p>two")
	scan(t, m)
	tidy(m)
	if n := len(m.State().Pages); n != 4 {
		t.Fatalf("%d pages", n)
	}
	want(t, m.Page(id).Link, 200, "two")
	want(t, m.Page(refiled).Link, 200, "two")
	if p := m.Page(refiled); p.DropPath != "refiled.html" {
		t.Fatalf("%+v", p)
	}
}

func TestMissingFilesShowWithoutFocus(t *testing.T) {
	t.Parallel() // it mostly waits
	m, _ := openUnhosted(t)
	write(t, vaultPath(m, "a.html"), "<title>A</title>")
	write(t, vaultPath(m, "b.html"), "<title>B</title>")
	follow(t, m)
	within(t, 4*time.Second, "pages", func() bool { return len(m.State().Pages) == 2 && isVault(m.vaultDir()) })
	time.Sleep(1500 * time.Millisecond) // until the Vault is tidy
	events, stop := m.Subscribe()
	defer stop()
	told := func(what string, ok func(State) bool) {
		t.Helper()
		limit := time.After(5 * time.Second)
		for {
			select {
			case e := <-events:
				if e.Type == "changed" && ok(m.State()) {
					return
				}
			case <-limit:
				t.Fatalf("the app wasn't told: %s", what)
			}
		}
	}
	if err := os.Remove(vaultPath(m, "a.html")); err != nil {
		t.Fatal(err)
	}
	told("a file was deleted", func(s State) bool { return s.Pages[0].NotInVault != s.Pages[1].NotInVault })
	away := m.vaultDir() + "-away"
	if err := os.Rename(m.vaultDir(), away); err != nil {
		t.Fatal(err)
	}
	told("the Vault is away", func(s State) bool { return s.Vault.Gone && s.Vault.Create })
	if err := os.Rename(away, m.vaultDir()); err != nil {
		t.Fatal(err)
	}
	told("the Vault is back", func(s State) bool { return !s.Vault.Gone })
}
