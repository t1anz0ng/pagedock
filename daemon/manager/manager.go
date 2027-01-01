// Package manager owns the library on disk and keeps Caddy in step with it.
package manager

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/host"
	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

const maxRequests = 500

type Manager struct {
	dir    string
	home   string
	names  bool // pages have names on the shared port
	server host.Server

	scan        sync.Mutex        // one drop folder scan at a time
	failed      map[string]string // files that couldn't be read, and why; guarded by scan
	watch       chan struct{}
	focus       chan struct{}
	focusLinked chan struct{}
	vault       chan struct{}   // the library changed, so the Vault may have to
	cantPut     map[string]bool // pages that couldn't be put in the Vault; guarded by scan
	remade      map[string]bool // pages whose converted page in the Vault may be old; nil before the first scan. Guarded by scan

	background atomic.Bool  // the person is using another app
	liveUntil  atomic.Int64 // when changes stop showing at once in the background, in Unix nanoseconds

	// write serialises changes; mu guards the fields below.
	write     sync.Mutex
	mu        sync.RWMutex
	lib       library.Library
	hostErr   string
	vaultErr  string                    // why pages can't be put in the Vault
	vaultStop bool                      // the next ones would fail too
	away      string                    // which files were missing from the Vault when the app was last told
	port      int                       // the shared port in use, or 0
	pick      bool                      // look at the chosen port again, even if the one in use is fine
	moved     string                    // why another port than the chosen one is in use
	text      map[string]string         // page id to searchable text
	needs     map[string][]library.Need // page id to what its code uses from the internet
	absent    map[string][]string       // page id to its own files that aren't there
	batch     Import
	cache     cacheReader
	requests  []host.Request
	activity  []Activity
	started   time.Time // when hosting last started; zero while it isn't running
	subs      map[chan Event]bool
	dirty     bool
}

// Event is pushed to connected clients.
type Event struct {
	Type     string        `json:"type"` // "request", "activity" or "changed"
	Request  *host.Request `json:"request,omitempty"`
	Activity *Activity     `json:"activity,omitempty"`
}

// Activity is something that happened other than a request.
type Activity struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`   // "agent", "file" or "server"
	Source string    `json:"source"` // the tool that made the page, when it is known
	Detail string    `json:"detail"`
	Result string    `json:"result"` // "added", "updated", "unchanged", "started", "stopped", "moved" or "failed"
	PageID string    `json:"pageId"`
}

// PageView is a page plus what the client would otherwise have to work out.
type PageView struct {
	library.Page
	Path   string `json:"path"`
	URL    string `json:"url"`
	LANURL string `json:"lanUrl"`
	Link   string `json:"link"`
	Root   string `json:"root"`
	// File is what the person can open and edit: the page's item in the Vault, or its linked folder. It is empty while there
	// is none. Root is no substitute, because an edit to the library's own copy is lost with the next version.
	File    string `json:"file"`
	Missing bool   `json:"missing"`
	// Online lists why the page isn't fully offline. It is empty when nothing was found.
	Online []library.Need `json:"online"`
	// MissingFiles lists the page's own files that it loads but that aren't there.
	MissingFiles []string `json:"missingFiles"`
	// NotInVault says that the page's file was deleted by hand. The page itself is still in the library.
	NotInVault bool `json:"notInVault"`
}

// Import is a group of pages that arrived through the drop folder around the same time.
type Import struct {
	Time    time.Time `json:"time"` // when the last one arrived
	PageIDs []string  `json:"pageIds"`
}

// importGap is how long the drop folder stays quiet between two imports.
const importGap = 5 * time.Minute

type State struct {
	Settings library.Settings `json:"settings"`
	Running  bool             `json:"running"`
	Error    string           `json:"error"`
	// PortNote says why another port than the chosen one is in use.
	PortNote   string             `json:"portNote"`
	BaseURL    string             `json:"baseUrl"`
	LANURL     string             `json:"lanUrl"`
	DataDir    string             `json:"dataDir"`
	StartedAt  *time.Time         `json:"startedAt"`
	Categories []library.Category `json:"categories"`
	Folders    []library.Folder   `json:"folders"`
	Pages      []PageView         `json:"pages"`
	Import     *Import            `json:"import"`
	Vault      VaultState         `json:"vault"`
}

// namesWork can be replaced in tests.
var namesWork = host.NamesWork

func newID() string { return strings.ToLower(rand.Text()[:12]) }

// Open loads the library in dir. home is where the drop folder, config and skills live.
func Open(dir, home string) (*Manager, error) {
	m := &Manager{dir: dir, home: home, names: namesWork(), watch: make(chan struct{}, 1), focus: make(chan struct{}, 1), focusLinked: make(chan struct{}, 1), vault: make(chan struct{}, 1), cantPut: map[string]bool{}, text: map[string]string{}, needs: map[string][]library.Need{}, absent: map[string][]string{}, failed: map[string]string{}, subs: map[chan Event]bool{}}
	for _, d := range []string{"pages", "Removed"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(m.file())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m.lib = library.Library{Format: 1, Settings: library.Settings{Port: freePort(8080), Hosting: true, Offline: true, DropDir: filepath.Join(home, "PageDock"), KeepVersions: 20}, Vault: 1}
		if err := m.save(m.lib); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &m.lib); err != nil {
			return nil, fmt.Errorf("library.json is damaged: %w", err)
		}
		if m.lib.Format == 0 {
			m.lib.Format = 1
			for i := range m.lib.Pages {
				m.lib.Pages[i].OldPort = m.lib.Pages[i].Port
			}
			if err := m.save(m.lib); err != nil {
				return nil, err
			}
		}
	}
	if m.lib.Secret == "" {
		m.lib.Secret = rand.Text()
		if err := m.save(m.lib); err != nil {
			return nil, err
		}
	}
	m.clean()
	for i := range m.lib.Pages {
		p := &m.lib.Pages[i]
		m.setText(p)
	}
	host.SetHooks(host.Hooks{OnRequest: m.record, Index: m.index, Notify: m.notify, Loads: m.sawLoad})
	m.apply()
	if err := m.writeConfig(); err != nil {
		return nil, err
	}
	return m, nil
}

// clean removes version folders left behind by an import that was interrupted.
func (m *Manager) clean() {
	left, _ := filepath.Glob(filepath.Join(m.dir, "cache-*"))
	for _, d := range left {
		_ = os.RemoveAll(d)
	}
	dirs, _ := filepath.Glob(filepath.Join(m.dir, "pages", "*", "*"))
	for _, d := range dirs {
		p := m.lib.Page(filepath.Base(filepath.Dir(d)))
		if p == nil || !slices.ContainsFunc(p.Versions, func(v library.Version) bool { return filepath.Base(d) == "v"+strconv.Itoa(v.Number) }) {
			_ = os.RemoveAll(d)
		}
	}
}

func freePort(from int) int {
	for p := from; p < from+200; p++ {
		if host.PortFree(p) {
			return p
		}
	}
	return from
}

func (m *Manager) file() string { return filepath.Join(m.dir, "library.json") }

func (m *Manager) save(l library.Library) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.file() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.file())
}

func clone(l library.Library) library.Library {
	data, _ := json.Marshal(l)
	var out library.Library
	_ = json.Unmarshal(data, &out)
	return out
}

// Update applies fn to a copy of the library and keeps the copy only if fn and saving succeed.
func (m *Manager) Update(fn func(*library.Library) error) error {
	m.write.Lock()
	defer m.write.Unlock()
	m.mu.RLock()
	next := clone(m.lib)
	m.mu.RUnlock()
	if err := fn(&next); err != nil {
		return err
	}
	// Views may have been counted while fn ran.
	m.mu.Lock()
	for i := range next.Pages {
		if p := m.lib.Page(next.Pages[i].ID); p != nil {
			next.Pages[i].Views, next.Pages[i].LastOpenedAt = p.Views, p.LastOpenedAt
		}
	}
	markMoves(&m.lib, &next)
	rememberPlaces(&m.lib, &next)
	if err := m.save(next); err != nil {
		m.mu.Unlock()
		return err
	}
	m.lib, m.dirty = next, false
	m.mu.Unlock()
	m.apply()
	m.publish(Event{Type: "changed"})
	m.tidyVault()
	return nil
}

// Flush saves view counts, which are not written on every request.
func (m *Manager) Flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dirty && m.save(m.lib) == nil {
		m.dirty = false
	}
}

func (m *Manager) Close() {
	m.Flush()
	_ = m.server.Apply(nil)
}

func (m *Manager) versionDir(id string, n int) string {
	return filepath.Join(m.dir, "pages", id, "v"+strconv.Itoa(n))
}

func (m *Manager) root(p *library.Page) string {
	if p.LinkPath != "" {
		return p.LinkPath
	}
	return m.versionDir(p.ID, p.Current)
}

func (m *Manager) readText(p *library.Page) string {
	return ingest.Text(filepath.Join(m.root(p), p.CurrentVersion().Entry))
}

func (m *Manager) apply() {
	m.choosePort()
	m.fixPorts()
	m.mu.RLock()
	var plan *host.Plan
	if m.lib.Settings.Hosting {
		plan = &host.Plan{Port: m.port, LAN: m.lib.Settings.LAN, Names: m.names, Secret: m.lib.Secret, CaddyDir: filepath.Join(m.dir, "caddy")}
		for _, f := range m.lib.FormerPorts {
			plan.Former = append(plan.Former, host.Former{Port: f.Port, Left: f.Left.Unix()})
		}
		for i := range m.lib.Pages {
			if p := &m.lib.Pages[i]; p.Enabled {
				s := host.Site{ID: p.ID, Path: m.lib.PagePath(p), Root: m.root(p), Entry: p.CurrentVersion().Entry, SPA: p.SPA, Browse: p.Browse}
				if m.ownPorts() {
					s.Port = p.Port
				}
				// Another app may have taken the old port. Then it can't be helped, and the page works without it.
				if m.names && p.OldPort != 0 && p.OldPort != m.port && m.free(p.OldPort) {
					s.OldPort = p.OldPort
				}
				plan.Sites = append(plan.Sites, s)
			}
		}
	}
	m.mu.RUnlock()
	msg := ""
	if err := m.server.Apply(plan); err != nil {
		msg = err.Error()
	}
	m.mu.Lock()
	failed, was := msg != "" && msg != m.hostErr, !m.started.IsZero()
	m.hostErr = msg
	running := plan != nil && msg == ""
	if running != was {
		m.started = time.Time{}
		if running {
			m.started = time.Now().UTC()
		}
	}
	address := "localhost:" + strconv.Itoa(m.shared())
	m.mu.Unlock()
	switch {
	case failed:
		m.note(Activity{Kind: "server", Detail: msg, Result: "failed"})
	case running && !was:
		m.note(Activity{Kind: "server", Detail: address, Result: "started"})
	case was && !running:
		m.note(Activity{Kind: "server", Detail: address, Result: "stopped"})
	}
}

// firstPagePort starts a range that common developer tools and macOS itself leave alone.
const firstPagePort = 42000

// free reports whether PageDock can listen on a port, or does so already.
func (m *Manager) free(port int) bool { return m.server.Holds(port) || host.PortFree(port) }

// shared is the port that all pages share. The caller holds mu.
func (m *Manager) shared() int {
	if m.port != 0 {
		return m.port
	}
	return m.lib.Settings.Port
}

// ownPorts reports whether pages need ports of their own. The caller holds mu.
func (m *Manager) ownPorts() bool { return !m.names || m.lib.Settings.LAN }

// portWait is how long a copy of PageDock that is closing may take to give up its port.
const portWait = 2 * time.Second

// choosePort decides which port to use for now. It is the one in Settings, unless another app holds
// that. Then it is the next free one until hosting starts again, because pages' links and what
// browsers saved for them belong to the chosen port.
func (m *Manager) choosePort() {
	m.mu.Lock()
	want, now, hosting, pick := m.lib.Settings.Port, m.port, m.lib.Settings.Hosting, m.pick
	m.pick = false
	if !hosting {
		m.port, m.moved = 0, ""
	}
	m.mu.Unlock()
	if !hosting || now != 0 && !pick && m.server.Holds(now) {
		return
	}
	port, why := want, ""
	for end := time.Now().Add(portWait); !m.free(port) && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	if !m.free(port) {
		m.mu.RLock()
		for port = want + 1; port < 65535 && m.portOK(&m.lib, port, "new") != nil; port++ {
		}
		m.mu.RUnlock()
		who := "another app"
		switch name := host.PortOwner(want); name {
		case "":
		case "pagedock": // it has a library of its own, or it would not have let this one start
			who = "another PageDock library"
		default:
			who = name
		}
		why = fmt.Sprintf("Port %d is in use by %s, so PageDock uses %d until it starts with %d free.", want, who, port, want)
	}
	m.mu.Lock()
	m.port = port
	news := why != "" && why != m.moved
	m.moved = why
	if m.names && port != m.lib.LastPort {
		l := &m.lib
		if l.LastPort != 0 {
			l.FormerPorts = append(l.FormerPorts, library.FormerPort{Port: l.LastPort, Left: time.Now().UTC()})
		}
		l.FormerPorts = slices.DeleteFunc(l.FormerPorts, func(f library.FormerPort) bool { return f.Port == port })
		l.FormerPorts = l.FormerPorts[max(0, len(l.FormerPorts)-maxFormer):]
		l.LastPort = port
		_ = m.save(m.lib)
	}
	m.mu.Unlock()
	_ = m.writeConfig() // agents read the address there
	if news {
		m.note(Activity{Kind: "server", Detail: why, Result: "moved"})
	}
}

// maxFormer is how many earlier shared ports are remembered.
const maxFormer = 4

// fixPorts gives pages a port of their own where they need one, and moves those whose port was
// taken by another app while PageDock was closed.
func (m *Manager) fixPorts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ownPorts() {
		return
	}
	changed := false
	for i := range m.lib.Pages {
		p := &m.lib.Pages[i]
		if p.Port == 0 || p.Enabled && m.lib.Settings.Hosting && !m.free(p.Port) {
			p.Port = m.nextPort(&m.lib)
			changed = true
		}
		if !m.names && p.OldPort == 0 {
			p.OldPort = p.Port // browsers save its data there from now on
			changed = true
		}
	}
	if changed {
		_ = m.save(m.lib)
	}
}

// Retry starts hosting again after an error such as a busy port.
func (m *Manager) Retry() {
	m.write.Lock()
	defer m.write.Unlock()
	m.mu.Lock()
	m.pick = true
	m.mu.Unlock()
	m.apply()
}

func lanIP() string {
	ifs, _ := net.Interfaces()
	slices.SortStableFunc(ifs, func(a, b net.Interface) int { // en0 is the main adapter on a Mac
		return strings.Compare(strings.TrimPrefix(a.Name, "en"), strings.TrimPrefix(b.Name, "en"))
	})
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || strings.HasPrefix(i.Name, "bridge") || strings.HasPrefix(i.Name, "docker") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				return n.IP.String()
			}
		}
	}
	return ""
}

func (m *Manager) State() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l := clone(m.lib)
	l.Settings.Port = m.shared()
	s := State{
		Settings: l.Settings, Running: l.Settings.Hosting && m.hostErr == "", Error: m.hostErr, DataDir: m.dir,
		PortNote:   m.moved,
		Categories: append([]library.Category{}, l.Categories...), Folders: append([]library.Folder{}, l.Folders...), Pages: []PageView{},
	}
	s.BaseURL = "http://localhost:" + strconv.Itoa(l.Settings.Port)
	if !m.started.IsZero() {
		at := m.started
		s.StartedAt = &at
	}
	if len(m.batch.PageIDs) > 0 {
		b := Import{Time: m.batch.Time, PageIDs: slices.Clone(m.batch.PageIDs)}
		s.Import = &b
	}
	s.Vault = m.vaultState(&l)
	ip := ""
	if l.Settings.LAN {
		if ip = lanIP(); ip != "" {
			s.LANURL = "http://" + ip + ":" + strconv.Itoa(l.Settings.Port)
		}
	}
	for i := range l.Pages {
		p := &l.Pages[i]
		v := PageView{Page: *p, Path: l.PagePath(p), Root: m.root(p), Link: s.BaseURL + "/p/" + p.ID}
		_, err := os.Stat(filepath.Join(v.Root, p.CurrentVersion().Entry))
		v.Missing = err != nil
		if p.LinkPath != "" {
			v.File = p.LinkPath
		} else if p.DropPath != "" && !s.Vault.Gone {
			if full := filepath.Join(l.Settings.DropDir, p.DropPath); there(full) {
				v.File = full
			}
		}
		v.NotInVault = p.DropPath != "" && !s.Vault.Gone && !there(filepath.Join(l.Settings.DropDir, p.DropPath))
		v.Online, v.MissingFiles = m.online(p), append([]string{}, m.absent[p.ID]...)
		if m.names {
			v.URL = host.PageOrigin(p.ID, l.Settings.Port) + "/"
		} else {
			v.URL = "http://localhost:" + strconv.Itoa(p.Port) + "/"
		}
		if ip != "" && p.Port != 0 {
			v.LANURL = "http://" + ip + ":" + strconv.Itoa(p.Port) + "/"
		}
		s.Pages = append(s.Pages, v)
	}
	return s
}

// Page returns one page, or nil.
func (m *Manager) Page(id string) *PageView {
	s := m.State()
	for i := range s.Pages {
		if s.Pages[i].ID == id {
			return &s.Pages[i]
		}
	}
	return nil
}

// Publish is a request to add a page, or a new version of one.
type Publish struct {
	PageID     string   `json:"pageId"`
	Name       string   `json:"name"`
	HTML       string   `json:"html"`
	Path       string   `json:"path"`
	Link       bool     `json:"link"`
	CategoryID string   `json:"categoryId"`
	FolderID   string   `json:"folderId"`
	Source     string   `json:"source"`
	SourceURL  string   `json:"sourceUrl"`
	Tags       []string `json:"tags"`

	dropPath, dropHash string
	written            time.Time  // when a dropped page was last changed
	saved              *vaultPage // what a Vault from another library says about the page
	refile             bool       // the dropped item belongs in another folder
}

// Publish stores a page and returns its id.
func (m *Manager) Publish(ctx context.Context, r Publish) (string, error) {
	if (r.HTML == "") == (r.Path == "") {
		return "", library.Errorf("Give either HTML or a path.")
	}
	if r.Path != "" && !filepath.IsAbs(r.Path) {
		return "", library.Errorf("The path must be absolute.")
	}
	m.mu.RLock()
	offline := m.lib.Settings.Offline
	old := m.lib.Page(r.PageID)
	linked := old != nil && old.LinkPath != ""
	m.mu.RUnlock()
	if r.PageID != "" && old == nil {
		return "", library.ErrNotFound
	}
	if linked {
		return "", library.Errorf("This page is served from its own folder. Change the files there instead.")
	}
	id := r.PageID
	if id == "" {
		id = newID()
	}
	if r.saved != nil {
		id = r.saved.ID
	}

	var info ingest.Info
	var err error
	staged := ""
	if r.Link {
		if id == r.PageID {
			return "", library.Errorf("A saved page can't become a linked one.")
		}
		if st, serr := os.Stat(r.Path); serr != nil || !st.IsDir() {
			return "", library.Errorf("Only a folder can be served in place.")
		}
		if err = ingest.Check(r.Path); err == nil {
			info, err = ingest.Inspect(r.Path)
		}
	} else {
		staged = filepath.Join(m.dir, "pages", id, "import-"+newID())
		defer func() {
			_ = os.RemoveAll(staged)
			_ = os.Remove(filepath.Dir(staged)) // only succeeds when nothing was kept
		}()
		if r.HTML != "" {
			info, err = ingest.CopyHTML(ctx, r.HTML, staged)
		} else {
			info, err = ingest.CopyPath(ctx, r.Path, staged)
		}
		if err == nil {
			if err = ingest.BakeData(staged, info.Entry); err == nil {
				info, err = ingest.Inspect(staged)
			}
		}
		if err == nil && offline && len(info.Externals) > 0 {
			info, err = m.offline(ctx, staged, info)
		}
	}
	if err != nil {
		return "", err
	}
	source := r.Source
	if source == "" {
		source = info.Meta["source"]
	}
	if r.SourceURL == "" {
		r.SourceURL = info.Meta["source-url"]
	}
	r.Tags = append(r.Tags, strings.Split(info.Meta["tags"], ",")...)
	if source == "" {
		source = library.SourceFrom(r.SourceURL)
	}
	if r.PageID == "" && r.dropPath != "" && r.SourceURL != "" && r.saved == nil {
		// An agent brought in an artifact that came from the Claude app's cache before. Keep one page.
		m.mu.RLock()
		for _, p := range m.lib.Pages {
			if p.SourceURL == r.SourceURL && (p.DropPath == "" || p.DropOwn) && p.LinkPath == "" {
				id, r.PageID = p.ID, p.ID
				if p.CategoryID != "" {
					r.CategoryID, r.FolderID = p.CategoryID, p.FolderID
				}
			}
		}
		m.mu.RUnlock()
	}

	err = m.Update(func(l *library.Library) error {
		now := time.Now().UTC()
		p := l.Page(id)
		if p == nil {
			if !r.written.IsZero() && r.written.Before(now) { // keeps the age of pages that are moved in
				now = r.written.UTC()
			}
			if r.saved != nil && !r.saved.UpdatedAt.IsZero() && r.saved.UpdatedAt.Before(now) {
				now = r.saved.UpdatedAt
			}
			if r.PageID != "" {
				return library.ErrNotFound
			}
			name := r.Name
			if strings.TrimSpace(name) == "" {
				name = info.Title
			}
			if name == "" && r.Path != "" {
				name = strings.TrimSuffix(filepath.Base(r.Path), filepath.Ext(r.Path))
			}
			if name == "" {
				name = "Untitled page"
			}
			np := library.Page{ID: id, Enabled: true, Source: source, SourceURL: r.SourceURL, Tags: library.CleanTags(r.Tags), CreatedAt: now}
			if r.saved != nil {
				r.saved.apply(&np)
			}
			if r.Link {
				np.LinkPath, np.LinkStamp = info.Root, stamp(info.Root)
			}
			if err := l.PlacePage(&np, name, r.CategoryID, r.FolderID); err != nil {
				return err
			}
			l.Pages = append(l.Pages, np)
			p = &l.Pages[len(l.Pages)-1]
		} else {
			// Publishing again keeps the page where the person filed it.
			if r.Name != "" {
				if err := l.PlacePage(p, r.Name, p.CategoryID, p.FolderID); err != nil {
					return err
				}
			}
			if r.SourceURL != "" {
				p.SourceURL = r.SourceURL
			}
			if p.Source == "" {
				p.Source = source
			}
			if r.dropPath != "" && p.CategoryID == "" && r.CategoryID != "" && (p.DropPath == "" || p.DropOwn && p.DropPath != r.dropPath) {
				if err := l.PlacePage(p, p.Name, r.CategoryID, r.FolderID); err != nil {
					return err
				}
			}
			p.Tags = library.CleanTags(append(p.Tags, r.Tags...))
		}
		if r.dropPath != "" {
			if own := filepath.Join(l.Settings.DropDir, p.DropPath); p.DropOwn && p.DropPath != "" && p.DropPath != r.dropPath && there(own) && !unread(own, p) {
				if err := m.setAside(own, p.ID); err != nil { // what the agent wrote takes its place
					return err
				}
			}
			p.DropPath, p.DropHash, p.DropOwn, p.DropMove = r.dropPath, r.dropHash, false, p.DropMove || r.refile
		}
		v := library.Version{Number: 1, CreatedAt: now, UpdatedAt: now, Entry: info.Entry, Files: info.Files, Bytes: info.Bytes, Source: source, Externals: info.Externals, Dropped: r.dropPath != ""}
		var last library.Version
		for _, old := range p.Versions {
			if old.Number > last.Number {
				last = old
			}
		}
		// An agent often saves the same file several times while it works. Count that as one version.
		merge := r.dropPath != "" && last.Dropped && last.Number == p.Current && now.Sub(last.CreatedAt) < mergeWindow
		if merge {
			v.Number, v.CreatedAt = last.Number, last.CreatedAt
			p.Versions = slices.DeleteFunc(p.Versions, func(o library.Version) bool { return o.Number == last.Number })
		} else {
			v.Number = last.Number + 1
		}
		if staged != "" {
			dst := m.versionDir(id, v.Number)
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			if err := os.Rename(staged, dst); err != nil {
				return err
			}
		}
		p.Versions = append(p.Versions, v)
		p.Current, p.UpdatedAt = v.Number, now
		if r.dropPath != "" {
			p.DropVersion = v.Number
			if r.saved != nil && r.saved.Ready && r.saved.Older {
				p.DropVersion = -1 // the file holds a version that isn't in this library
			}
		}
		m.prune(p, l.Settings.KeepVersions)
		m.setText(p)
		return nil
	})
	return id, err
}

// mergeWindow is how long after a version starts that saves from the drop folder are merged into it.
const mergeWindow = 2 * time.Minute

// prune sets aside the oldest versions beyond keep, for the app to move to the Trash.
func (m *Manager) prune(p *library.Page, keep int) {
	for i := 0; keep > 0 && len(p.Versions) > keep && i < len(p.Versions); {
		v := p.Versions[i]
		if v.Number == p.Current {
			i++
			continue
		}
		dir := m.versionDir(p.ID, v.Number)
		if err := os.Rename(dir, filepath.Join(m.dir, "Removed", fmt.Sprintf("%s v%d %s", p.Slug, v.Number, newID()))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return
		}
		p.Versions = slices.Delete(p.Versions, i, i+1)
	}
}

func (m *Manager) setText(p *library.Page) {
	t, n, a := m.readText(p), ingest.Needs(m.root(p)), ingest.Missing(m.root(p), p.CurrentVersion().Entry)
	m.mu.Lock()
	m.text[p.ID], m.needs[p.ID], m.absent[p.ID] = t, n, a
	m.mu.Unlock()
}

// online combines the files that couldn't be saved, what the code shows and what browsers reported.
func (m *Manager) online(p *library.Page) []library.Need {
	v := p.CurrentVersion()
	out := library.MergeNeeds(m.needs[p.ID], v.Loads)
	for _, u := range v.Externals {
		out = ingest.AddNeed(out, "files", u)
	}
	return out
}

// maxLoadHosts keeps a page from filling the library with made-up reports.
const maxLoadHosts = 30

// sawLoad remembers that a page asked the internet for something while it ran.
func (m *Manager) sawLoad(id, address, use string) {
	kind := "files"
	switch {
	case strings.HasPrefix(use, "connect-"):
		kind = "data"
	case strings.HasPrefix(use, "frame-"), strings.HasPrefix(use, "child-"), strings.HasPrefix(use, "object-"):
		kind = "embed"
	}
	seen := ingest.AddNeed(nil, kind, address)
	if len(seen) == 0 {
		return
	}
	known := func(l *library.Library) (*library.Version, bool) {
		p := l.Page(id)
		if p == nil {
			return nil, true
		}
		for i := range p.Versions {
			if v := &p.Versions[i]; v.Number == p.Current {
				for _, n := range v.Loads {
					if n.Kind == kind && (slices.Contains(n.Hosts, seen[0].Hosts[0]) || len(n.Hosts) >= maxLoadHosts) {
						return v, true
					}
				}
				return v, false
			}
		}
		return nil, true
	}
	m.mu.RLock()
	_, done := known(&m.lib)
	m.mu.RUnlock()
	if done {
		return
	}
	// The report came through the server, which a change may be waiting to reload, so it isn't held up here.
	go func() {
		m.write.Lock()
		defer m.write.Unlock()
		m.mu.Lock()
		v, done := known(&m.lib)
		if !done {
			v.Loads = library.MergeNeeds(v.Loads, seen)
			m.dirty = true
		}
		m.mu.Unlock()
		if !done {
			m.publish(Event{Type: "changed"})
		}
	}()
}

func (m *Manager) offline(ctx context.Context, dir string, info ingest.Info) (ingest.Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	left, err := ingest.MakeOffline(ctx, dir)
	if err != nil {
		return info, err
	}
	next, err := ingest.Inspect(dir)
	next.Externals = left
	return next, err
}

// MakeOffline saves web assets for the version being served.
func (m *Manager) MakeOffline(ctx context.Context, id string) error {
	p := m.Page(id)
	if p == nil {
		return library.ErrNotFound
	}
	if p.LinkPath != "" {
		return library.Errorf("This page is served from its own folder, so PageDock won't change its files.")
	}
	info, err := m.offline(ctx, p.Root, ingest.Info{})
	if err != nil {
		return err
	}
	return m.Update(func(l *library.Library) error {
		lp := l.Page(id)
		if lp == nil {
			return library.ErrNotFound
		}
		for i := range lp.Versions {
			if v := &lp.Versions[i]; v.Number == p.Current {
				v.Externals, v.Files, v.Bytes, v.Loads = info.Externals, info.Files, info.Bytes, nil
				m.setText(lp)
			}
		}
		return nil
	})
}

func (m *Manager) portOK(l *library.Library, port int, self string) error {
	if port < 1024 || port > 65535 {
		return library.Errorf("Choose a port between 1024 and 65535.")
	}
	if self != "" && l.Settings.Port == port || slices.ContainsFunc(l.Pages, func(p library.Page) bool { return p.ID != self && (p.Port == port || p.OldPort == port) }) {
		return library.Errorf("Port %d is already used in PageDock.", port)
	}
	if !m.free(port) {
		return library.Errorf("Port %d is already in use by another app.", port)
	}
	return nil
}

func (m *Manager) nextPort(l *library.Library) int {
	for p := firstPagePort; p < 65535; p++ {
		if m.portOK(l, p, "new") == nil {
			return p
		}
	}
	return 0
}

// PagePatch changes the fields that are set.
type PagePatch struct {
	Name       *string   `json:"name"`
	CategoryID *string   `json:"categoryId"`
	FolderID   *string   `json:"folderId"`
	Tags       *[]string `json:"tags"`
	Notes      *string   `json:"notes"`
	Source     *string   `json:"source"`
	Favorite   *bool     `json:"favorite"`
	Enabled    *bool     `json:"enabled"`
	SPA        *bool     `json:"spa"`
	Browse     *bool     `json:"browse"`
	Port       *int      `json:"port"`
	Version    *int      `json:"version"`
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func (m *Manager) PatchPage(id string, r PagePatch) error {
	return m.Update(func(l *library.Library) error {
		p := l.Page(id)
		if p == nil {
			return library.ErrNotFound
		}
		name, cat, folder := p.Name, p.CategoryID, p.FolderID
		set(&name, r.Name)
		if r.CategoryID != nil && *r.CategoryID != cat {
			cat, folder = *r.CategoryID, ""
		}
		set(&folder, r.FolderID)
		if err := l.PlacePage(p, name, cat, folder); err != nil {
			return err
		}
		if r.Tags != nil {
			p.Tags = library.CleanTags(*r.Tags)
		}
		set(&p.Notes, r.Notes)
		set(&p.Source, r.Source)
		set(&p.Favorite, r.Favorite)
		set(&p.Enabled, r.Enabled)
		set(&p.SPA, r.SPA)
		set(&p.Browse, r.Browse)
		if r.Port != nil && *r.Port != p.Port {
			if err := m.portOK(l, *r.Port, id); err != nil {
				return err
			}
			p.Port = *r.Port
		}
		if r.Version != nil && *r.Version != p.Current {
			if !slices.ContainsFunc(p.Versions, func(v library.Version) bool { return v.Number == *r.Version }) {
				return library.ErrNotFound
			}
			p.Current, p.UpdatedAt = *r.Version, time.Now().UTC()
			m.setText(p)
		}
		return nil
	})
}

type SettingsPatch struct {
	Port         *int    `json:"port"`
	LAN          *bool   `json:"lan"`
	Hosting      *bool   `json:"hosting"`
	Offline      *bool   `json:"offline"`
	DropDir      *string `json:"dropDir"`
	KeepVersions *int    `json:"keepVersions"`
	VaultSeen    *bool   `json:"vaultSeen"` // the person was told that their pages are in the Vault
	// NextPort moves to the next free port.
	NextPort bool `json:"nextPort"`
}

func (m *Manager) PatchSettings(r SettingsPatch) error {
	moved, done, undo := func(*library.Library) {}, func() {}, func() {}
	if r.DropDir != nil {
		if err := m.checkDropDir(*r.DropDir); err != nil {
			return err
		}
		m.scan.Lock()
		defer m.scan.Unlock()
		if dir := filepath.Clean(*r.DropDir); dir != filepath.Clean(m.vaultDir()) {
			r.DropDir = &dir
			var err error
			if moved, done, undo, err = m.changeVault(dir); err != nil {
				undo()
				return err
			}
		}
	}
	err := m.Update(func(l *library.Library) error {
		s := &l.Settings
		m.mu.RLock()
		now := m.shared()
		m.mu.RUnlock()
		if r.NextPort {
			p := freePort(now + 1)
			r.Port = &p
		}
		if r.Port != nil && (*r.Port != now || *r.Port != s.Port) {
			if err := m.portOK(l, *r.Port, ""); err != nil {
				return err
			}
			s.Port = *r.Port
			m.mu.Lock()
			m.pick = true
			m.mu.Unlock()
		}
		set(&s.LAN, r.LAN)
		set(&s.Hosting, r.Hosting)
		set(&s.Offline, r.Offline)
		set(&s.KeepVersions, r.KeepVersions)
		if r.VaultSeen != nil && *r.VaultSeen {
			l.VaultNews = false
		}
		if r.DropDir != nil && *r.DropDir != s.DropDir {
			s.DropDir = *r.DropDir
			moved(l)
		}
		return nil
	})
	if err != nil {
		undo()
	} else {
		done()
		err = m.writeConfig()
	}
	if r.DropDir != nil {
		select {
		case m.watch <- struct{}{}:
		default:
		}
		m.allowPutting()
	}
	return err
}

// Delete runs a library delete and moves the saved files of the removed pages to Removed,
// where the app hands them to the system Trash. Linked folders are never touched.
func (m *Manager) Delete(fn func(*library.Library) ([]string, error)) error {
	// Without this a scan could bring a page back before its dropped file is gone.
	m.scan.Lock()
	defer m.scan.Unlock()
	var ids []string
	names, dropped := map[string]string{}, map[string]string{}
	err := m.Update(func(l *library.Library) (err error) {
		for _, p := range l.Pages {
			names[p.ID] = p.Slug
			if p.DropPath != "" {
				dropped[p.ID] = filepath.Join(l.Settings.DropDir, p.DropPath)
			}
		}
		ids, err = fn(l)
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		from := filepath.Join(m.dir, "pages", id)
		if _, serr := os.Stat(from); serr == nil {
			err = errors.Join(err, os.Rename(from, filepath.Join(m.dir, "Removed", names[id]+" "+id)))
		}
		if d := dropped[id]; d != "" {
			if _, serr := os.Lstat(d); serr == nil {
				err = errors.Join(err, m.setAside(d, id))
			}
		}
		m.mu.Lock()
		delete(m.text, id)
		delete(m.needs, id)
		delete(m.absent, id)
		m.batch.PageIDs = slices.DeleteFunc(m.batch.PageIDs, func(b string) bool { return b == id })
		m.mu.Unlock()
	}
	return err
}

//go:embed welcome.html
var welcome string

// Welcome adds the page that explains PageDock.
func (m *Manager) Welcome(ctx context.Context) (string, error) {
	return m.Publish(ctx, Publish{HTML: welcome})
}

// Hit is a search result.
type Hit struct {
	PageID  string `json:"pageId"`
	Snippet string `json:"snippet"`
}

// Search finds pages that contain every word of the query, best matches first.
func (m *Manager) Search(query string) []Hit {
	words := strings.Fields(strings.ToLower(query))
	hits := []Hit{}
	if len(words) == 0 {
		return hits
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	type scored struct {
		Hit
		score int
		at    time.Time
	}
	var found []scored
	for i := range m.lib.Pages {
		p := &m.lib.Pages[i]
		name := strings.ToLower(p.Name)
		place := ""
		if c := m.lib.Category(p.CategoryID); c != nil {
			place = c.Name
		}
		if f := m.lib.Folder(p.FolderID); f != nil {
			place += " " + f.Name
		}
		meta := strings.ToLower(strings.Join(append([]string{p.Source, p.SourceURL, p.Notes, place}, p.Tags...), " "))
		text := m.text[p.ID]
		if p.LinkPath != "" {
			text = m.readText(p)
		}
		low := strings.ToLower(text)
		s := scored{Hit: Hit{PageID: p.ID}, at: p.UpdatedAt}
		for _, w := range words {
			switch {
			case strings.HasPrefix(name, w):
				s.score += 8
			case strings.Contains(name, w):
				s.score += 5
			case strings.Contains(meta, w):
				s.score += 3
			case strings.Contains(low, w):
				s.score++
				if s.Snippet == "" {
					if phrase := strings.Join(words, " "); strings.Contains(low, phrase) {
						w = phrase
					}
					s.Snippet = snippet(text, low, w)
				}
			default:
				s.score = -1
			}
			if s.score < 0 {
				break
			}
		}
		if s.score > 0 {
			found = append(found, s)
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return b.at.Compare(a.at)
	})
	for _, s := range found {
		hits = append(hits, s.Hit)
	}
	return hits
}

func snippet(text, low, word string) string {
	if len(text) != len(low) { // lowercasing changed byte offsets
		text = low
	}
	i := strings.Index(low, word)
	from, to := max(0, i-24), min(len(text), i+len(word)+120)
	s := strings.TrimSpace(strings.ToValidUTF8(text[from:to], ""))
	if from > 0 {
		s = "…" + s
	}
	return s
}

func (m *Manager) record(r host.Request) {
	m.mu.Lock()
	m.requests = append(m.requests, r)
	if len(m.requests) > maxRequests {
		m.requests = slices.Clone(m.requests[len(m.requests)-maxRequests:])
	}
	if r.PageView {
		if p := m.lib.Page(r.PageID); p != nil {
			p.Views++
			t := r.Time.UTC()
			p.LastOpenedAt, m.dirty = &t, true
		}
	}
	m.mu.Unlock()
	m.publish(Event{Type: "request", Request: &r})
}

// Requests returns recent requests, oldest first.
func (m *Manager) Requests() []host.Request {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]host.Request{}, m.requests...)
}

// note records something that happened and tells connected clients.
func (m *Manager) note(a Activity) {
	a.Time = time.Now().UTC()
	m.mu.Lock()
	m.activity = append(m.activity, a)
	if len(m.activity) > maxRequests {
		m.activity = slices.Clone(m.activity[len(m.activity)-maxRequests:])
	}
	m.mu.Unlock()
	m.publish(Event{Type: "activity", Activity: &a})
}

// Activities returns what happened recently, oldest first.
func (m *Manager) Activities() []Activity {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Activity{}, m.activity...)
}

func (m *Manager) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 256)
	m.mu.Lock()
	m.subs[ch] = true
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs, ch)
		m.mu.Unlock()
	}
}

func (m *Manager) publish(e Event) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for ch := range m.subs {
		select {
		case ch <- e:
		default: // a slow client misses live rows, never blocks a request
		}
	}
}

// index builds the browsable listing for a path, or nil when nothing lives there.
func (m *Manager) index(path string) *host.Listing {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l := &m.lib
	link := func(p *library.Page) host.Item {
		return host.Item{Name: p.Name, Href: host.EscapePath(l.PagePath(p)) + "/", Detail: strings.Join(p.Tags, ", ")}
	}
	section := func(title, cat, folder string) host.Section {
		s := host.Section{Title: title}
		for _, f := range l.Folders {
			if f.CategoryID == cat && f.ParentID == folder {
				s.Items = append(s.Items, host.Item{Name: f.Name, Href: host.EscapePath(l.FolderPath(cat, f.ID)) + "/", Detail: "Folder"})
			}
		}
		for i := range l.Pages {
			if p := &l.Pages[i]; p.Enabled && p.CategoryID == cat && p.FolderID == folder {
				s.Items = append(s.Items, link(p))
			}
		}
		return s
	}
	page := func(title, up string, s ...host.Section) *host.Listing {
		return &host.Listing{Title: title, Up: up, Sections: slices.DeleteFunc(s, func(s host.Section) bool { return len(s.Items) == 0 })}
	}
	if path == "" {
		all := []host.Section{section("Inbox", "", "")}
		for _, c := range l.Categories {
			all = append(all, section(c.Name, c.ID, ""))
		}
		return page("PageDock", "", all...)
	}
	if path == "/"+library.InboxSlug {
		return page("Inbox", "/", section("", "", ""))
	}
	for _, c := range l.Categories {
		if path == l.FolderPath(c.ID, "") {
			return page(c.Name, "/", section("", c.ID, ""))
		}
	}
	for _, f := range l.Folders {
		if path == l.FolderPath(f.CategoryID, f.ID) {
			return page(f.Name, host.EscapePath(l.FolderPath(f.CategoryID, f.ParentID))+"/", section("", f.CategoryID, f.ID))
		}
	}
	return nil
}
