package host

import (
	"encoding/json"
	"html/template"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
)

// Request is one served request.
type Request struct {
	Time     time.Time `json:"time"`
	PageID   string    `json:"pageId"`
	Method   string    `json:"method"`
	Path     string    `json:"path"`
	Status   int       `json:"status"`
	Bytes    int       `json:"bytes"`
	Millis   float64   `json:"millis"`
	Client   string    `json:"client"`
	PageView bool      `json:"pageView"`
}

// Listing is the content of an index page.
type Listing struct {
	Title, Up string
	Sections  []Section
}

type Section struct {
	Title string
	Items []Item
}

type Item struct{ Name, Href, Detail string }

// Hooks connect the Caddy handlers to the library.
type Hooks struct {
	OnRequest func(Request)
	Index     func(path string) *Listing
	// Notify re-reads the drop folder and returns what to tell the caller.
	Notify func(path string) any
	// Loads says that a page asked the internet for something. use is the CSP directive it falls under.
	Loads func(page, address, use string)
}

var hooks atomic.Pointer[Hooks]

func SetHooks(h Hooks) { hooks.Store(&h) }

// PreviewAgent marks requests from PageDock's own preview, which are not counted.
const PreviewAgent = "PageDock-Preview"

// NotifyPath is where agents say that the drop folder changed.
const NotifyPath = "/_pagedock/notify"

func init() {
	caddy.RegisterModule(Notify{})
	caddy.RegisterModule(Activity{})
	caddy.RegisterModule(Index{})
	caddy.RegisterModule(Loads{})
}

// Activity reports each request that passes through it.
type Activity struct {
	Page  string `json:"page"`
	Entry string `json:"entry"`
}

func (Activity) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_activity", New: func() caddy.Module { return new(Activity) }}
}

func (a Activity) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	h := hooks.Load()
	if h == nil || h.OnRequest == nil || strings.Contains(r.UserAgent(), PreviewAgent) {
		return next.ServeHTTP(w, r)
	}
	local := r.URL.Path
	orig := r.Context().Value(caddyhttp.OriginalRequestCtxKey).(http.Request)
	start := time.Now()
	rec := caddyhttp.NewResponseRecorder(w, nil, nil)
	err := next.ServeHTTP(rec, r)
	status := rec.Status()
	if he, ok := err.(caddyhttp.HandlerError); ok {
		status = he.StatusCode
	} else if status == 0 {
		status = http.StatusOK
	}
	client := r.RemoteAddr
	if i := strings.LastIndexByte(client, ':'); i > 0 {
		client = strings.Trim(client[:i], "[]")
	}
	h.OnRequest(Request{
		Time: start, PageID: a.Page, Method: r.Method, Path: orig.URL.Path, Status: status, Bytes: rec.Size(),
		Millis: float64(time.Since(start).Microseconds()) / 1000, Client: client,
		PageView: r.Method == http.MethodGet && status < 400 && (local == "/" || local == "/"+a.Entry),
	})
	return err
}

// Notify lets any local program ask for the drop folder to be read again. It needs no token:
// it accepts no content, and only programs on this computer may call it, not web pages.
type Notify struct{}

func (Notify) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_notify", New: func() caddy.Module { return new(Notify) }}
}

func (Notify) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	h := hooks.Load()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	switch {
	// Browsers always send Origin or Sec-Fetch-Site with a POST, and programs do not. Checking the
	// host name stops a website whose domain was pointed at this computer.
	case !net.ParseIP(ip).IsLoopback(), r.Header.Get("Origin") != "", r.Header.Get("Sec-Fetch-Site") != "",
		host != "localhost" && !net.ParseIP(strings.Trim(host, "[]")).IsLoopback():
		return caddyhttp.Error(http.StatusForbidden, nil)
	case r.Method != http.MethodPost:
		w.Header().Set("Allow", "POST")
		return caddyhttp.Error(http.StatusMethodNotAllowed, nil)
	case h == nil || h.Notify == nil:
		return caddyhttp.Error(http.StatusServiceUnavailable, nil)
	}
	var body struct {
		Path string `json:"path"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body) // the body is optional
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(h.Notify(body.Path))
}

// loadsPath is where browsers report what a page asks the internet for.
const loadsPath = "/_pagedock/loads"

// loadsPolicy blocks nothing. It makes browsers report each address that isn't on this computer.
const loadsPolicy = "default-src 'self' data: blob: 'unsafe-inline' 'unsafe-eval' http://localhost:* http://127.0.0.1:* ws://localhost:* ws://127.0.0.1:* http://*.localhost:* ws://*.localhost:*; report-uri " + loadsPath

// Loads receives those reports. A page could send false ones, but only about itself.
type Loads struct {
	Page string `json:"page"`
}

func (Loads) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_loads", New: func() caddy.Module { return new(Loads) }}
}

func (l Loads) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	var body struct {
		Report struct {
			Blocked   string `json:"blocked-uri"`
			Directive string `json:"violated-directive"`
			Effective string `json:"effective-directive"`
		} `json:"csp-report"`
	}
	if r.Method == http.MethodPost && json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body) == nil {
		use := body.Report.Effective
		if use == "" {
			use, _, _ = strings.Cut(body.Report.Directive, " ")
		}
		if h := hooks.Load(); h != nil && h.Loads != nil {
			h.Loads(l.Page, body.Report.Blocked, use)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Index lists the library, so it can be browsed from a phone.
type Index struct {
	// Missing makes it say that there is no such page, with this address as the way back.
	Missing string `json:"missing,omitempty"`
}

func (Index) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.pagedock_index", New: func() caddy.Module { return new(Index) }}
}

func (i Index) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	var l *Listing
	if h := hooks.Load(); h != nil && h.Index != nil && i.Missing == "" {
		l = h.Index(strings.TrimSuffix(r.URL.Path, "/"))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if l == nil {
		w.WriteHeader(http.StatusNotFound)
		l = &Listing{Title: "Page not found", Up: i.Missing}
		if l.Up == "" {
			l.Up = "/"
		}
	}
	return indexPage.Execute(w, l)
}

var indexPage = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#f2f2f4;--card:#fff;--ink:#1d1d1f;--dim:#6e6e73;--line:#0000000f}
@media(prefers-color-scheme:dark){:root{--bg:#1c1c1e;--card:#2a2a2d;--ink:#f5f5f7;--dim:#a1a1a6;--line:#ffffff14}}
body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.4 -apple-system,system-ui,sans-serif}
main{max-width:640px;margin:0 auto;padding:40px 16px}h1{font-size:28px;margin:4px 4px 24px}
h2{font-size:14px;color:var(--dim);margin:28px 4px 8px}ul{list-style:none;margin:0;padding:0;background:var(--card);border-radius:12px;overflow:hidden}
li+li{border-top:1px solid var(--line)}li a{display:block;padding:12px 16px;color:inherit;text-decoration:none;overflow-wrap:anywhere}li a:hover{background:var(--line)}
small{display:block;color:var(--dim)}.up{color:var(--dim);margin-left:4px;text-decoration:none}p{color:var(--dim);margin-left:4px}
</style><main>{{if .Up}}<a class="up" href="{{.Up}}">‹ Back</a>{{end}}<h1>{{.Title}}</h1>
{{range .Sections}}{{if .Title}}<h2>{{.Title}}</h2>{{end}}<ul>{{range .Items}}<li><a href="{{.Href}}">{{.Name}}{{if .Detail}}<small>{{.Detail}}</small>{{end}}</a></li>{{end}}</ul>{{else}}<p>Nothing to show here.</p>{{end}}</main></html>`))

var (
	_ caddyhttp.MiddlewareHandler = (*Activity)(nil)
	_ caddyhttp.MiddlewareHandler = (*Index)(nil)
	_ caddyhttp.MiddlewareHandler = (*Notify)(nil)
	_ caddyhttp.MiddlewareHandler = (*Loads)(nil)
)
