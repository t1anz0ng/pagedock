package host

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
)

// A browser keeps what a page saves under the page's address, and only a script at that address can
// read it. So when a page has a new address, a browser's first visit goes past the old one:
//
//	new address  ->  old address/_pagedock/move  ->  new address/_pagedock/keep  ->  the page
//
// collect.js reads the data at the old address and posts it to the new one, where keep.js saves it.
// A cookie remembers that this is done. Nothing is removed from the old address.

const (
	movePath = "/_pagedock/move"
	keepPath = "/_pagedock/keep"
	// ThumbnailAgent marks requests for pictures of pages, which have no saved data to look for.
	ThumbnailAgent = "PageDock-Thumbnail"

	tripTime    = 10 * time.Minute
	maxTrips    = 1000
	maxKeep     = 80 << 20
	rememberFor = 400 * 24 * 60 * 60 // seconds, the longest that browsers allow
)

//go:embed pack.js
var packScript string

//go:embed collect.js
var collectScript string

//go:embed keep.js
var keepScript string

func init() {
	caddy.RegisterModule(Collect{})
	caddy.RegisterModule(Move{})
}

// Source is an address that a page had before.
type Source struct {
	Key    string `json:"key"`    // names it in the cookie
	Origin string `json:"origin"` // such as http://localhost:42000
	// Own says that only this page used the address, and that it can still be opened there.
	Own bool `json:"own,omitempty"`
	// Open is a port to listen on for just as long as the visit takes.
	Open int `json:"open,omitempty"`
	// Left is when that port was given up. It can take a moment to come free.
	Left int64 `json:"left,omitempty"`
}

// trip is one visit to an old address.
type trip struct {
	page, home, path string
	from             Source
	kept             bool // the data has arrived
	until            time.Time
}

var trips = struct {
	sync.Mutex
	m map[string]*trip
}{m: map[string]*trip{}}

func newTrip(t *trip) string {
	trips.Lock()
	defer trips.Unlock()
	now := time.Now()
	for id, o := range trips.m {
		if now.After(o.until) {
			delete(trips.m, id)
		}
	}
	if len(trips.m) >= maxTrips {
		return ""
	}
	id := rand.Text()
	t.until = now.Add(tripTime)
	trips.m[id] = t
	return id
}

func findTrip(id string) (trip, bool) {
	trips.Lock()
	defer trips.Unlock()
	t := trips.m[id]
	if t == nil || time.Now().After(t.until) {
		return trip{}, false
	}
	return *t, true
}

// Collect stands in front of a page at its current address and brings in what it saved at earlier ones.
type Collect struct {
	Page string   `json:"page"`
	Home string   `json:"home"` // the page's current origin
	From []Source `json:"from"`
}

func (Collect) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_collect", New: func() caddy.Module { return new(Collect) }}
}

func (c Collect) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	if r.URL.Path == keepPath && r.Method == http.MethodPost {
		return c.keep(w, r)
	}
	if !opensPage(r) || strings.Contains(r.UserAgent(), ThumbnailAgent) || r.URL.Query().Get("pagedock") == "kept" {
		return next.ServeHTTP(w, r)
	}
	done := c.done(r)
	for _, s := range c.From {
		if slices.Contains(done, s.Key) || s.Open != 0 && !openBriefly(s.Open, time.Unix(s.Left, 0)) {
			continue
		}
		id := newTrip(&trip{page: c.Page, home: c.Home, path: r.URL.RequestURI(), from: s})
		if id == "" {
			break
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Location", s.Origin+movePath+"?trip="+id)
		w.WriteHeader(http.StatusTemporaryRedirect)
		return nil
	}
	if len(done) > 0 {
		c.remember(w, done) // starts its time again
	}
	return next.ServeHTTP(w, r)
}

// opensPage reports whether a browser is opening a page in a tab, rather than a script, a frame or a program asking.
func opensPage(r *http.Request) bool {
	if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

// cookie is named after the port because ports share cookies but not what pages save.
func (c Collect) cookie() string {
	u, _ := url.Parse(c.Home)
	return cookiePrefix + u.Port()
}

const (
	cookiePrefix = "pagedock-"
	// seenPrefix is for a digest of what was found at a port, to notice when that hasn't changed.
	seenPrefix = "pagedock-seen-"
)

// done lists the addresses that this browser has been to, leaving out ones that no longer matter.
// It counts visits made from other ports too: what was collected there comes along from there.
func (c Collect) done(r *http.Request) []string {
	var out []string
	for _, v := range r.Cookies() {
		if !strings.HasPrefix(v.Name, cookiePrefix) || strings.HasPrefix(v.Name, seenPrefix) {
			continue
		}
		for k := range strings.SplitSeq(v.Value, ".") {
			if !slices.Contains(out, k) && slices.ContainsFunc(c.From, func(s Source) bool { return s.Key == k }) {
				out = append(out, k)
			}
		}
	}
	return out
}

// setCookie hides the cookie from the page's own scripts, except for the digest, which keep.js reads.
func setCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: rememberFor, HttpOnly: !strings.HasPrefix(name, seenPrefix), SameSite: http.SameSiteLaxMode})
}

func (c Collect) remember(w http.ResponseWriter, done []string) {
	setCookie(w, c.cookie(), strings.Join(done, "."))
}

var digest = regexp.MustCompile("^[0-9a-f]{64}$")

func (c Collect) keep(w http.ResponseWriter, r *http.Request) error {
	if id := r.URL.Query().Get("done"); id != "" { // keep.js has saved everything
		t, ok := findTrip(id)
		if !ok || !t.kept || t.page != c.Page || r.Header.Get("Origin") != c.Home {
			return caddyhttp.Error(http.StatusForbidden, nil)
		}
		trips.Lock()
		delete(trips.m, id)
		trips.Unlock()
		if done := c.done(r); !slices.Contains(done, t.from.Key) {
			c.remember(w, append(done, t.from.Key))
		}
		if seen := r.URL.Query().Get("seen"); digest.MatchString(seen) && t.from.Open != 0 {
			setCookie(w, seenPrefix+strconv.Itoa(t.from.Open), seen)
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxKeep)
	form, err := r.MultipartReader()
	if err != nil {
		return caddyhttp.Error(http.StatusBadRequest, err)
	}
	fields := map[string][]byte{}
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return caddyhttp.Error(http.StatusBadRequest, err)
		}
		if fields[part.FormName()], err = io.ReadAll(part); err != nil {
			return caddyhttp.Error(http.StatusBadRequest, err)
		}
	}
	// Only the page's own old address may say what it had saved. Without this check any website
	// could put data into a page.
	id := string(fields["trip"])
	t, ok := findTrip(id)
	if !ok || t.page != c.Page || t.home != c.Home || r.Header.Get("Origin") != t.from.Origin || !json.Valid(fields["data"]) {
		return caddyhttp.Error(http.StatusForbidden, nil)
	}
	trips.Lock()
	if t := trips.m[id]; t != nil {
		t.kept = true
	}
	trips.Unlock()
	info := map[string]any{"path": t.path, "done": keepPath + "?done=" + id, "from": strings.TrimPrefix(t.from.Origin, "http://"), "seen": seenPrefix + strconv.Itoa(t.from.Open)}
	if t.from.Own {
		info["stay"] = t.from.Origin + movePath + "?stay=1&trip=" + id
	}
	var data bytes.Buffer
	json.HTMLEscape(&data, fields["data"])
	return script(w, `<script type="application/json" id="data">`+data.String()+`</script>`, info, keepScript)
}

// Move answers at an old address.
type Move struct {
	Home string `json:"home"` // where to send someone whose visit is no longer known
}

func (Move) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_move", New: func() caddy.Module { return new(Move) }}
}

func (m Move) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	q := r.URL.Query()
	id := q.Get("trip")
	t, ok := findTrip(id)
	if !ok || "http://"+r.Host != t.from.Origin {
		if m.Home == "" {
			return caddyhttp.Error(http.StatusNotFound, nil)
		}
		http.Redirect(w, r, m.Home+"/", http.StatusTemporaryRedirect)
		return nil
	}
	return script(w, "", map[string]any{
		"page": t.page, "id": id, "path": t.path, "keep": t.home + keepPath, "own": t.from.Own, "stay": q.Get("stay") != "",
	}, collectScript)
}

// script answers with a page that only runs a script.
func script(w http.ResponseWriter, before string, info map[string]any, code string) error {
	data, err := json.Marshal(info) // escapes <, > and &
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "origin") // the Origin header is checked afterwards
	_, err = fmt.Fprintf(w, "<!doctype html><html lang=\"en\"><meta charset=\"utf-8\"><meta name=\"color-scheme\" content=\"light dark\"><title>Opening…</title><body>%s<script>const TRIP = %s\n%s</script></body></html>", before, data, packScript+code)
	return err
}

// brief holds the ports that are open for a visit. Ports that PageDock used earlier aren't kept,
// because the person may have given them up for something else.
var brief = struct {
	sync.Mutex
	m map[int]*time.Timer
}{m: map[int]*time.Timer{}}

const briefly = 15 * time.Second

// openBriefly answers visits on an earlier port for a moment. It reports false when another app has the port.
func openBriefly(port int, left time.Time) bool {
	brief.Lock()
	defer brief.Unlock()
	if t := brief.m[port]; t != nil {
		t.Reset(briefly)
		return true
	}
	for !PortFree(port) {
		if time.Since(left) > 5*time.Second {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		if r.URL.Path != movePath || (Move{}).ServeHTTP(w, r, nil) != nil {
			w.WriteHeader(http.StatusNotFound)
		}
	})}
	var open []net.Listener
	for _, a := range listen(port, false) {
		l, err := net.Listen("tcp", a)
		if err != nil {
			for _, l := range open {
				l.Close()
			}
			return false
		}
		open = append(open, l)
	}
	for _, l := range open {
		go func() { _ = srv.Serve(l) }()
	}
	brief.m[port] = time.AfterFunc(briefly, func() { closeBrief(port, srv) })
	return true
}

func closeBrief(port int, srv *http.Server) {
	brief.Lock()
	defer brief.Unlock()
	delete(brief.m, port)
	_ = srv.Close()
}

// PageOrigin is a page's address on the shared port. Browsers treat each name as a site of its own,
// so the scripts of one page can't read another.
func PageOrigin(id string, port int) string {
	return "http://" + id + ".localhost:" + strconv.Itoa(port)
}

var (
	_ caddyhttp.MiddlewareHandler = (*Collect)(nil)
	_ caddyhttp.MiddlewareHandler = (*Move)(nil)
)
