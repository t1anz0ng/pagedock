package manager

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/claudecache"
	"github.com/t1anz0ng/pagedock/daemon/host"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// These tests run against a real in-process Caddy.

func open(t *testing.T) (*Manager, string) {
	t.Helper()
	home := t.TempDir()
	m, err := Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	if s := m.State(); !s.Running {
		t.Fatalf("not hosting: %s", s.Error)
	}
	t.Cleanup(m.Close)
	return m, home
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func want(t *testing.T, url string, code int, text string) {
	t.Helper()
	if c, b := get(t, url); c != code || !strings.Contains(b, text) {
		t.Fatalf("%s: got %d %.200q, want %d containing %q", url, c, b, code, text)
	}
}

func publish(t *testing.T, m *Manager, p Publish) *PageView {
	t.Helper()
	id, err := m.Publish(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return m.Page(id)
}

func ptr[T any](v T) *T { return &v }

func TestOrganiseAndServe(t *testing.T) {
	m, _ := open(t)
	base := m.State().BaseURL
	p := publish(t, m, Publish{HTML: "<title>销售 报告</title><p>第一版 revenue", SourceURL: "https://claude.ai/public/artifacts/x"})
	if p.Name != "销售 报告" || p.Source != "claude" || p.Path != "/inbox/销售-报告" {
		t.Fatalf("%+v", p)
	}
	want(t, p.URL, 200, "第一版")
	want(t, base+p.Path+"?a=1", 200, "第一版")
	want(t, base+"/", 200, "销售 报告")

	var cat, folder string
	err := m.Update(func(l *library.Library) error {
		c, _ := l.AddCategory("c1", "Work", "", "")
		cat = c.ID
		f, err := l.AddFolder("f1", "Q1", cat, "")
		folder = f.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.PatchPage(p.ID, PagePatch{CategoryID: &cat, FolderID: &folder}); err != nil {
		t.Fatal(err)
	}
	old := base + p.Path
	p = m.Page(p.ID)
	if p.Path != "/work/q1/销售-报告" {
		t.Fatal(p.Path)
	}
	want(t, p.URL, 200, "第一版")
	want(t, p.Link, 200, "第一版")
	want(t, old, 404, "not found")
	want(t, base+"/work/q1/", 200, "销售 报告")

	// A second version replaces the first, and the first can be restored.
	p = publish(t, m, Publish{PageID: p.ID, HTML: "<title>x</title><p>第二版"})
	if p.Current != 2 || p.Name != "销售 报告" {
		t.Fatalf("%+v", p)
	}
	want(t, p.URL, 200, "第二版")
	if h := m.Search("第二版"); len(h) != 1 || h[0].PageID != p.ID {
		t.Fatalf("%+v", h)
	}
	if err := m.PatchPage(p.ID, PagePatch{Version: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	want(t, p.URL, 200, "第一版")
	if len(m.Search("第二版")) != 0 || len(m.Search("work revenue")) != 1 {
		t.Fatal("search does not follow the served version")
	}
	if v := m.Page(p.ID).Views; v < 5 {
		t.Fatalf("views = %d", v)
	}

	// Turning a page off, then deleting its folder.
	if err := m.PatchPage(p.ID, PagePatch{Enabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	want(t, p.Link, 404, "")
	if err := m.Delete(func(l *library.Library) ([]string, error) { return l.DeleteFolder(folder) }); err != nil {
		t.Fatal(err)
	}
	if got, _ := filepath.Glob(filepath.Join(m.dir, "Removed", "*", "v1", "index.html")); len(got) != 1 || len(m.State().Pages) != 0 {
		t.Fatal("deleted files were not kept for the Trash")
	}
}

func TestBuiltAppInPlace(t *testing.T) {
	m, home := open(t)
	app := filepath.Join(home, "app")
	write(t, filepath.Join(app, "package.json"), "{}")
	write(t, filepath.Join(app, "index.html"), "<p>template")
	write(t, filepath.Join(app, "dist", "index.html"), `<title>App</title><script src="/assets/a.js"></script>`)
	write(t, filepath.Join(app, "dist", "assets", "a.js"), "app()")
	write(t, filepath.Join(app, "dist", ".env"), "SECRET")
	p := publish(t, m, Publish{Path: app, Link: true})
	if p.Port == 0 || p.Root != filepath.Join(app, "dist") {
		t.Fatalf("%+v", p)
	}
	want(t, p.URL+"assets/a.js", 200, "app()")
	want(t, p.URL+".env", 404, "")
	want(t, p.URL+"route/one", 404, "")
	if err := m.PatchPage(p.ID, PagePatch{SPA: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	want(t, p.URL+"route/one", 200, "assets/a.js")
	want(t, p.URL+"assets/a.js", 200, "app()")
	want(t, m.State().BaseURL+p.Path+"/route", 200, "assets/a.js")
	want(t, p.Link+"/assets/a.js", 200, "app()")
	// Linked files are live, and deleting the page leaves them alone.
	write(t, filepath.Join(app, "dist", "assets", "a.js"), "app2()")
	want(t, p.URL+"assets/a.js", 200, "app2()")
	if err := m.Delete(func(l *library.Library) ([]string, error) { return l.DeletePage(p.ID) }); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(app, "dist", "index.html")) {
		t.Fatal("linked folder was removed")
	}
}

func TestBusyPortIsReported(t *testing.T) {
	m, _ := open(t)
	srv := &http.Server{Addr: "127.0.0.1:18999"}
	go srv.ListenAndServe()
	defer srv.Close()
	time.Sleep(50 * time.Millisecond)
	if err := m.PatchSettings(SettingsPatch{Port: ptr(18999)}); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatal(err)
	}
	if err := m.PatchSettings(SettingsPatch{Hosting: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(m.State().BaseURL); err == nil {
		t.Fatal("still hosting")
	}
}

func TestDropFolder(t *testing.T) {
	m, home := open(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var cfg Config
	data, err := os.ReadFile(filepath.Join(home, ".pagedock", "config.json"))
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		t.Fatal(err)
	}

	// An agent writes a file and sends the HTTP request.
	file := write(t, filepath.Join(cfg.DropDir, "Work", "Reports", "sales.html"),
		`<title>Sales</title><meta name="pagedock:source" content="gemini"><meta name="pagedock:tags" content="a, b"><p>one`)
	notify := func() (out struct {
		OK       bool
		Pages    []notifyPage
		Problems map[string]string
	}) {
		body, _ := json.Marshal(map[string]string{"path": file})
		res, err := http.Post(cfg.NotifyURL, "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	r := notify()
	if !r.OK || len(r.Pages) != 1 || m.State().Pages[0].Path != "/work/reports/sales" {
		t.Fatalf("%+v", r)
	}
	want(t, r.Pages[0].Link, 200, "one")
	s := m.State()
	if p := s.Pages[0]; p.Source != "gemini" || len(p.Tags) != 2 || len(s.Categories) != 1 || len(s.Folders) != 1 {
		t.Fatalf("%+v", s)
	}
	if r = notify(); r.Pages[0].Version != 1 {
		t.Fatal("an unchanged file made a new version")
	}

	// Web pages may not call it, whatever address they use for this Mac.
	for k, v := range map[string]string{"Origin": "http://localhost:42000", "Sec-Fetch-Site": "same-origin", "Host": "evil.example"} {
		req, _ := http.NewRequest("POST", cfg.NotifyURL, nil)
		req.Header.Set(k, v)
		if k == "Host" {
			req.Host = v
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatalf("%s: %d", k, res.StatusCode)
		}
	}

	// Without a request, the watcher picks up changes, including in new folders.
	go m.Watch(ctx)
	events, stop := m.Subscribe()
	defer stop()
	time.Sleep(200 * time.Millisecond)
	write(t, file, "<title>Sales</title><p>two")
	write(t, filepath.Join(cfg.DropDir, "Home", "trip", "index.html"), "<title>Trip</title><img src=a.png>")
	deadline := time.After(6 * time.Second)
	for {
		s = m.State()
		if len(s.Pages) == 2 && len(m.Search("two")) == 1 {
			break
		}
		select {
		case <-events:
		case <-deadline:
			t.Fatalf("watcher missed the change: %+v", s.Pages)
		}
	}
	if n := len(s.Pages[0].Versions); n != 1 {
		t.Fatalf("quick saves were not merged: %d versions", n)
	}
	if s.Pages[1].Path != "/home/trip" {
		t.Fatal(s.Pages[1].Path)
	}

	time.Sleep(200 * time.Millisecond) // the watcher notes a change just after saving it
	var log []string
	for _, a := range m.Activities() {
		log = append(log, strings.Join([]string{a.Kind, a.Source, a.Detail, a.Result}, " "))
	}
	for _, line := range []string{"agent gemini Work/Reports/sales.html added", "agent gemini Work/Reports/sales.html unchanged", "file gemini Work/Reports/sales.html updated", "file  Home/trip added"} {
		if !slices.Contains(log, line) {
			t.Errorf("no %q in %q", line, log)
		}
	}
	if !strings.HasPrefix(log[0], "server  localhost:") || s.StartedAt == nil {
		t.Errorf("no server start in %q", log)
	}

	// Deleting a page moves its dropped file away too, so it does not come back.
	if err := m.Delete(func(l *library.Library) ([]string, error) { return l.DeletePage(s.Pages[0].ID) }); err != nil {
		t.Fatal(err)
	}
	if r = notify(); len(r.Pages) != 0 || exists(file) {
		t.Fatalf("%+v", r)
	}
	if err := m.PatchSettings(SettingsPatch{DropDir: &home}); err == nil {
		t.Fatal("the home folder was accepted as a drop folder")
	}
}

func TestMigratedPagesKeepTheirDate(t *testing.T) {
	m, home := open(t)
	old := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	f := write(t, filepath.Join(home, "PageDock", "Archive", "old.html"), "<title>Old</title>")
	write(t, filepath.Join(home, "PageDock", ".staging", "half.html"), "<title>Half</title>")
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
	m.Scan(context.Background(), "file", 0)
	s := m.State()
	if len(s.Pages) != 1 || !s.Pages[0].CreatedAt.Equal(old) || !s.Pages[0].UpdatedAt.Equal(old) {
		t.Fatalf("%+v", s.Pages)
	}
}

func TestReopenKeepsLibrary(t *testing.T) {
	m, home := open(t)
	p := publish(t, m, Publish{HTML: "<title>Keep</title><p>kept"})
	get(t, p.URL)
	m.Close()
	m2, err := Open(m.dir, home)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	q := m2.Page(p.ID)
	if q == nil || q.Views != 1 || q.URL != p.URL {
		t.Fatalf("%+v", q)
	}
	want(t, q.URL, 200, "kept")
}

func TestPagesAreSeparateOrigins(t *testing.T) {
	m, home := open(t)
	a := publish(t, m, Publish{HTML: "<title>A</title>one"})
	b := publish(t, m, Publish{HTML: "<title>B</title>two"})
	if a.Port == b.Port || a.Port == m.State().Settings.Port {
		t.Fatal("pages share an origin")
	}
	// The library's own origin must never answer with a page's content.
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(m.State().BaseURL + a.Path + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 307 || res.Header.Get("Location") != a.URL || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal(res.StatusCode, res.Header)
	}

	// A port taken while PageDock was closed is replaced.
	m.Close()
	var other net.Listener
	var err2 error
	for range 40 { // the port can take a moment to come free
		if other, err2 = net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(a.Port)); err2 == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err2 != nil {
		t.Fatal(err2)
	}
	defer other.Close()
	// Caddy closes its ports in any order, so the library's own port can take a moment longer.
	within(t, 2*time.Second, "the library's port is free", func() bool { return host.PortFree(m.State().Settings.Port) })
	m2, err := Open(m.dir, home)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if s := m2.State(); !s.Running {
		t.Fatalf("not hosting: %s", s.Error)
	}
	if q := m2.Page(a.ID); q.Port == a.Port {
		t.Fatal("kept a busy port")
	}
	want(t, m2.Page(a.ID).Link, 200, "one")
}

func TestOldVersionsArePruned(t *testing.T) {
	m, _ := open(t)
	if err := m.PatchSettings(SettingsPatch{KeepVersions: ptr(3)}); err != nil {
		t.Fatal(err)
	}
	id := ""
	for range 5 {
		id = publish(t, m, Publish{PageID: id, HTML: "<title>P</title>x"}).ID
	}
	p := m.Page(id)
	left, _ := filepath.Glob(filepath.Join(m.dir, "pages", id, "*"))
	gone, _ := filepath.Glob(filepath.Join(m.dir, "Removed", "*"))
	if len(p.Versions) != 3 || p.Current != 5 || len(left) != 3 || len(gone) != 2 {
		t.Fatalf("%+v %v %v", p.Versions, left, gone)
	}
	id, err := m.Welcome(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want(t, m.Page(id).URL, 200, "PageDock")
}

func TestSharingOnNetwork(t *testing.T) {
	m, _ := open(t)
	p := publish(t, m, Publish{HTML: "<title>L</title>shared"})
	for _, lan := range []bool{true, false, true} {
		if err := m.PatchSettings(SettingsPatch{LAN: &lan}); err != nil {
			t.Fatal(err)
		}
		if s := m.State(); !s.Running {
			t.Fatalf("lan=%v: %s", lan, s.Error)
		}
		want(t, p.URL, 200, "shared")
		ip := lanIP()
		if ip == "" {
			t.Skip("no local network here")
		}
		c := http.Client{Timeout: 2 * time.Second}
		res, err := c.Get("http://" + ip + ":" + strconv.Itoa(p.Port) + "/")
		if err == nil {
			res.Body.Close()
		}
		if (err == nil) != lan {
			t.Fatalf("lan=%v: reachable from the network: %v", lan, err == nil)
		}
	}
}

func TestWhatNeedsInternet(t *testing.T) {
	m, home := open(t)
	drop := m.State().Settings.DropDir
	write(t, filepath.Join(drop, "Work", "still.html"), `<title>Still</title><p>hi`)
	write(t, filepath.Join(drop, "Work", "live.html"), `<title>Live</title><script>fetch("https://api.test.com/")</script>`)
	m.Scan(context.Background(), "agent", 0)
	find := func(name string) PageView {
		for _, p := range m.State().Pages {
			if p.Name == name {
				return p
			}
		}
		t.Fatalf("no page %s", name)
		return PageView{}
	}
	if s := m.State(); s.Import == nil || len(s.Import.PageIDs) != 2 {
		t.Fatalf("import: %+v", s.Import)
	}
	if n := find("Live").Online; len(n) != 1 || n[0].Kind != "data" {
		t.Fatalf("live: %v", n)
	}
	still := find("Still")
	if len(still.Online) != 0 {
		t.Fatalf("still: %v", still.Online)
	}

	// What a browser reports is added, and survives a restart.
	report := func(address string) {
		body := `{"csp-report":{"blocked-uri":"` + address + `","effective-directive":"script-src-elem"}}`
		res, err := http.Post(still.URL+"_pagedock/loads", "application/csp-report", strings.NewReader(body))
		if err != nil || res.StatusCode != 204 {
			t.Fatal(err, res)
		}
		res.Body.Close()
	}
	report("inline")
	report("http://192.168.1.4/x.js")
	report("https://cdn.test.com/late.js")
	for i := 0; len(find("Still").Online) == 0; i++ {
		if i > 100 {
			t.Fatal("the report was lost")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := find("Still").Online; len(n) != 1 || n[0].Kind != "files" || !slices.Equal(n[0].Hosts, []string{"cdn.test.com"}) {
		t.Fatalf("%v", n)
	}
	m.Close()
	m2, err := Open(filepath.Join(home, "data"), home)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if n := m2.Page(still.ID).Online; len(n) != 1 {
		t.Fatalf("after reopening: %v", n)
	}
}

func TestImportFromClaudeCache(t *testing.T) {
	m, home := open(t)
	look := func() (last CachedArtifacts) {
		m.ClaudeCache(context.Background(), func(c CachedArtifacts) { last = c })
		if !last.Done {
			t.Fatal("the list never finished")
		}
		return last
	}
	if c := look(); !strings.Contains(c.Error, "no saved pages") {
		t.Fatalf("without the Claude app: %+v", c)
	}
	dir := filepath.Join(home, claudecache.Dirs[0])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	add := func(n, body string) {
		key := "1/0/_dk_https://claude.ai https://00000000-0000-4000-8000-00000000000" + n + ".frame.claudeusercontent.com/_f/179784199" + n + "-a/index.html"
		if _, err := claudecache.WriteForTest(dir, key, body); err != nil {
			t.Fatal(err)
		}
	}
	add("1", "<title>Plain</title><p>hello")
	add("2", `<title>Stored</title><script>window.claude.use("db")</script>`)
	const design = "1/0/_dk_https://claude.ai https://00000000-0000-4000-8000-000000000009.frame.claudeusercontent.com/_f/1797841999-a/project/"
	for name, body := range map[string]string{"A.dc.html": "<p>a", "B.dc.html": "<p>b", "canvas.json": `{"title":"Shop","boards":{"A.dc.html":{"title":"Checkout"}}}`} {
		if _, err := claudecache.WriteForTest(dir, design+name, body); err != nil {
			t.Fatal(err)
		}
	}
	add("3", `<title>Partial</title><img src="img/a.png"><img src="data:image/png;base64,x">`)
	list := look()
	if list.Error != "" || list.Checked != 6 || list.Total != 6 {
		t.Fatalf("%+v", list)
	}
	got := map[string]CachedArtifact{}
	for _, it := range list.Items {
		got[it.Title] = it
	}
	a, b := got["Shop · Checkout"], got["Shop · B"]
	if of, _, _ := strings.Cut(a.ID, "#"); a.Design != "Shop" || b.Design != "Shop" || !strings.HasPrefix(b.ID, of+"#") || got["Plain"].Design != "" {
		t.Fatalf("%+v", list)
	}
	if got["Plain"].State != "ready" || got["Stored"].State != "account" || got["Partial"].State != "incomplete" {
		t.Fatalf("%+v", list)
	}
	if err := m.ImportClaudeCache(context.Background(), []string{got["Plain"].ID}); err != nil {
		t.Fatal(err)
	}
	s := m.State()
	p := s.Pages[0]
	if len(s.Pages) != 1 || p.Name != "Plain" || p.Source != "claude" || p.SourceURL != got["Plain"].ID || p.CreatedAt.Unix() != 1797841991 || s.Import == nil {
		t.Fatalf("%+v", s)
	}
	want(t, p.URL, 200, "hello")
	if list = look(); !slices.ContainsFunc(list.Items, func(i CachedArtifact) bool { return i.Title == "Plain" && i.State == "imported" }) {
		t.Fatalf("%+v", list)
	}
	if err := m.ImportClaudeCache(context.Background(), []string{"https://claude.ai/artifact/gone"}); err == nil {
		t.Fatal("a missing page was reported as imported")
	}
	// An incomplete page says so, until an agent brings the whole artifact in. It stays one page.
	if err := m.ImportClaudeCache(context.Background(), []string{got["Partial"].ID}); err != nil {
		t.Fatal(err)
	}
	partial := func() PageView {
		for _, p := range m.State().Pages {
			if p.SourceURL == got["Partial"].ID {
				return p
			}
		}
		t.Fatal("no page")
		return PageView{}
	}
	before := partial()
	if !slices.Equal(before.MissingFiles, []string{"img/a.png"}) {
		t.Fatalf("%v", before.MissingFiles)
	}
	dst := filepath.Join(m.State().Settings.DropDir, "Work", "partial")
	write(t, filepath.Join(dst, "img", "a.png"), "PNG")
	write(t, filepath.Join(dst, "index.html"), `<title>Partial</title><meta name="pagedock:source-url" content="`+before.SourceURL+`"><img src="img/a.png">`)
	m.Scan(context.Background(), "agent", 0)
	if after := partial(); after.ID != before.ID || after.Current != 2 || len(after.MissingFiles) != 0 || after.Path != "/work/partial" || len(m.State().Pages) != 2 {
		t.Fatalf("%+v", after)
	}
	if left, _ := filepath.Glob(filepath.Join(home, "data", "cache-*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
