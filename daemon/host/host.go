// Package host runs Caddy in-process and turns a library into Caddy file_server config.
package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/caddyserver/caddy/v2"
	_ "github.com/caddyserver/caddy/v2/modules/caddyhttp/fileserver"
	_ "github.com/caddyserver/caddy/v2/modules/caddyhttp/headers"
	_ "github.com/caddyserver/caddy/v2/modules/caddyhttp/rewrite"
	_ "github.com/caddyserver/caddy/v2/modules/filestorage"
)

// Site is one page to serve.
type Site struct {
	ID     string
	Path   string // decoded, no trailing slash
	Root   string
	Entry  string
	SPA    bool
	Browse bool
	// Port is a port that only this page uses, or 0. It is needed for other devices, and for
	// browsers that can't open the page's name on the shared port.
	Port int
	// OldPort is where the page was before it had a name on the shared port, or 0. Browsers may
	// still keep data of the page there.
	OldPort int
}

// Plan is everything Caddy should be serving.
type Plan struct {
	Port int
	LAN  bool
	// Names serves each page as <id>.localhost on the shared port.
	Names bool
	// Secret signs PageDock's cookies. See collect.go.
	Secret string
	// Former are the shared ports used before this one.
	Former   []Former
	Sites    []Site
	CaddyDir string
}

// Former is a shared port that was given up at some time.
type Former struct {
	Port int   `json:"port"`
	Left int64 `json:"left"` // Unix time
}

type obj = map[string]any

var hasV6 = sync.OnceValue(func() bool {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		return false
	}
	l.Close()
	return true
})

func listen(port int, lan bool) []string {
	p := strconv.Itoa(port)
	if lan {
		return []string{":" + p}
	}
	if hasV6() {
		return []string{"127.0.0.1:" + p, "[::1]:" + p}
	}
	return []string{"127.0.0.1:" + p}
}

// EscapePath percent-encodes a decoded path.
func EscapePath(p string) string { return (&url.URL{Path: p}).EscapedPath() }

func (s Site) handlers() []any {
	files := obj{"handler": "file_server", "root": s.Root, "index_names": []string{s.Entry, "index.html"}, "hide": []string{".*"}}
	if s.Browse {
		files["browse"] = obj{}
	}
	routes := []any{}
	if s.SPA {
		// Same as the Caddyfile's `try_files {path} /index.html`, leaving folders to file_server.
		routes = append(routes, obj{
			"match":  []any{obj{"not": []any{obj{"file": obj{"root": s.Root, "try_files": []string{"{http.request.uri.path}", "{http.request.uri.path}/"}}}}}},
			"handle": []any{obj{"handler": "rewrite", "uri": "/" + EscapePath(s.Entry)}},
		})
	}
	routes = append(routes, obj{"handle": []any{files}})
	return []any{
		obj{"handler": "pagedock_activity", "page": s.ID, "entry": s.Entry},
		obj{"handler": "headers", "response": obj{"set": obj{"Cache-Control": []string{"no-cache"}, "Content-Security-Policy-Report-Only": []string{loadsPolicy}}}},
		obj{"handler": "subroute", "routes": routes},
	}
}

// loopback are the names of this computer that don't belong to one page.
var loopback = []string{"localhost", "127.0.0.1", "::1"}

// Config builds the Caddy JSON for a plan.
func Config(p Plan) ([]byte, error) {
	routes := []any{}
	servers := obj{}
	https := obj{"disable": true}
	forward := func(origin, rest string) obj {
		return obj{"handler": "static_response", "status_code": 307, "headers": obj{
			"Location":      []string{origin + rest},
			"Cache-Control": []string{"no-store"},
		}}
	}
	loads := func(s Site) obj {
		return obj{"match": []any{obj{"path": []string{loadsPath}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_loads", "page": s.ID}}}
	}
	if p.Names {
		for _, s := range p.Sites {
			from := []Source{}
			for _, f := range slices.Backward(p.Former) { // the last one has what was collected before
				from = append(from, Source{Key: fmt.Sprintf("%d-%d", f.Port, f.Left), Origin: PageOrigin(s.ID, f.Port), Open: f.Port, Left: f.Left})
			}
			if s.OldPort != 0 {
				from = append(from, Source{Key: strconv.Itoa(s.OldPort), Origin: "http://localhost:" + strconv.Itoa(s.OldPort), Own: true})
			}
			routes = append(routes, obj{"match": []any{obj{"host": []string{s.ID + ".localhost"}}}, "terminal": true, "handle": []any{obj{"handler": "subroute", "routes": []any{
				loads(s),
				obj{"handle": append([]any{obj{"handler": "pagedock_collect", "page": s.ID, "home": PageOrigin(s.ID, p.Port), "from": from, "secret": p.Secret}}, s.handlers()...)},
			}}}})
		}
		// A name that belongs to no page, or to one that is off.
		routes = append(routes, obj{"match": []any{obj{"host": []string{"*.localhost"}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_index", "missing": "http://localhost:" + strconv.Itoa(p.Port) + "/"}}})
	}
	routes = append(routes, obj{"match": []any{obj{"path": []string{NotifyPath}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_notify"}}})
	for _, s := range p.Sites {
		// The library's address only forwards to a page. Serving it there would put every page in
		// one origin, where the scripts of one page could read all the others.
		for _, prefix := range []string{s.Path, "/p/" + s.ID} { // the second survives renaming and moving
			to := func(match obj, origin string) {
				with := func(path string) []any {
					m := obj{"path": []string{path}}
					for k, v := range match {
						m[k] = v
					}
					return []any{m}
				}
				routes = append(routes,
					obj{"match": with(prefix), "terminal": true, "handle": []any{forward(origin, "/{http.request.uri.prefixed_query}")}},
					obj{"match": with(prefix + "/*"), "terminal": true, "handle": []any{
						obj{"handler": "rewrite", "strip_path_prefix": EscapePath(prefix)}, forward(origin, "{http.request.uri}")}})
			}
			if p.Names {
				to(obj{"host": loopback}, PageOrigin(s.ID, p.Port))
			}
			if s.Port != 0 {
				to(nil, "http://{http.request.host}:"+strconv.Itoa(s.Port))
			}
		}
		for _, port := range s.ports() {
			own := []any{loads(s)}
			if p.Names {
				home := PageOrigin(s.ID, p.Port)
				own = append(own,
					obj{"match": []any{obj{"path": []string{movePath}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_move", "home": home, "page": s.ID, "secret": p.Secret}}},
					// A browser with data that can't be copied has this cookie, and uses the page here.
					obj{"match": []any{obj{"host": loopback, "not": []any{obj{"header_regexp": obj{"Cookie": obj{"pattern": "(^|; )" + stayPrefix + s.ID + "=" + sign(p.Secret, s.ID, "stay") + "(;|$)"}}}}}},
						"terminal": true, "handle": []any{forward(home, "{http.request.uri}")}})
			}
			servers[fmt.Sprintf("page-%s-%d", s.ID, port)] = obj{
				"listen": listen(port, p.LAN && port == s.Port), "automatic_https": https, "protocols": []string{"h1"},
				"routes": append(own, obj{"handle": s.handlers()}),
			}
		}
	}
	routes = append(routes, obj{"handle": []any{obj{"handler": "pagedock_index"}}})
	servers["library"] = obj{"listen": listen(p.Port, p.LAN), "automatic_https": https, "protocols": []string{"h1"}, "routes": routes}
	return json.Marshal(obj{
		"admin":   obj{"disabled": true, "config": obj{"persist": false}},
		"storage": obj{"module": "file_system", "root": p.CaddyDir},
		"logging": obj{"logs": obj{"default": obj{"level": "ERROR"}}},
		"apps":    obj{"http": obj{"servers": servers}},
	})
}

// ports are those that only this page uses.
func (s Site) ports() []int {
	var out []int
	for _, p := range []int{s.Port, s.OldPort} {
		if p != 0 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func (p Plan) ports() []int {
	out := []int{p.Port}
	for _, s := range p.Sites {
		out = append(out, s.ports()...)
	}
	return out
}

// Server applies plans to the running Caddy instance.
type Server struct {
	mu      sync.Mutex
	current []byte
	ports   map[int]bool
}

// PortFree reports whether nothing is listening on a port. Caddy shares ports with
// SO_REUSEPORT, so without this check a clash between two Caddys would go unnoticed.
func PortFree(port int) bool {
	addrs := []string{"127.0.0.1", ""}
	if hasV6() {
		addrs = append(addrs, "::1")
	}
	for _, a := range addrs {
		l, err := net.Listen("tcp", net.JoinHostPort(a, strconv.Itoa(port)))
		if err != nil {
			return false
		}
		l.Close()
	}
	return true
}

// Holds reports whether this server is already listening on a port.
func (s *Server) Holds(port int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ports[port]
}

// PortOwner names the app that listens on a port, or returns "" when that isn't known.
func PortOwner(port int) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-Fc").Output()
	for line := range strings.Lines(string(out)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "c"); ok {
			return name
		}
	}
	return ""
}

// Apply makes Caddy serve the plan; nil stops it.
func (s *Server) Apply(p *Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p == nil {
		s.current, s.ports = nil, nil
		return caddy.Stop()
	}
	cfg, err := Config(*p)
	if err != nil {
		return err
	}
	if bytes.Equal(cfg, s.current) {
		return nil
	}
	ports := map[int]bool{}
	for _, port := range p.ports() {
		if !s.ports[port] && !PortFree(port) {
			return fmt.Errorf("Port %d is already in use by another app.", port)
		}
		ports[port] = true
	}
	if err := caddy.Load(cfg, false); err != nil {
		return err
	}
	s.current, s.ports = cfg, ports
	return nil
}
