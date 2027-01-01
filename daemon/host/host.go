// Package host runs Caddy in-process and turns a library into Caddy file_server config.
package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"sync"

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
	Port   int
}

// Plan is everything Caddy should be serving.
type Plan struct {
	Port     int
	LAN      bool
	Sites    []Site
	CaddyDir string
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

// Config builds the Caddy JSON for a plan.
func Config(p Plan) ([]byte, error) {
	routes := []any{obj{"match": []any{obj{"path": []string{NotifyPath}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_notify"}}}}
	servers := obj{}
	https := obj{"disable": true}
	for _, s := range p.Sites {
		// The library's address only forwards to a page. Serving it there would put every page in
		// one origin, where the scripts of one page could read all the others.
		forward := func(rest string) obj {
			return obj{"handler": "static_response", "status_code": 307, "headers": obj{
				"Location":      []string{"http://{http.request.host}:" + strconv.Itoa(s.Port) + rest},
				"Cache-Control": []string{"no-store"},
			}}
		}
		for _, prefix := range []string{s.Path, "/p/" + s.ID} { // the second survives renaming and moving
			routes = append(routes,
				obj{"match": []any{obj{"path": []string{prefix}}}, "terminal": true, "handle": []any{forward("/{http.request.uri.prefixed_query}")}},
				obj{"match": []any{obj{"path": []string{prefix + "/*"}}}, "terminal": true, "handle": []any{
					obj{"handler": "rewrite", "strip_path_prefix": EscapePath(prefix)}, forward("{http.request.uri}")}})
		}
		servers["page-"+s.ID] = obj{
			"listen": listen(s.Port, p.LAN), "automatic_https": https, "protocols": []string{"h1"},
			"routes": []any{
				obj{"match": []any{obj{"path": []string{loadsPath}}}, "terminal": true, "handle": []any{obj{"handler": "pagedock_loads", "page": s.ID}}},
				obj{"handle": s.handlers()},
			},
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

func (p Plan) ports() []int {
	out := []int{p.Port}
	for _, s := range p.Sites {
		out = append(out, s.Port)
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
