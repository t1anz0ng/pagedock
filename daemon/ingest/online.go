package ingest

import (
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

const maxCode = 16 << 20

var (
	claudeUse = regexp.MustCompile(`\bwindow\s*\.\s*(?:claude|storage)\b|\bclaude\s*\.\s*complete\s*\(`)
	// A request names its address directly, or through a constant.
	request = regexp.MustCompile("(?:\\bfetch|\\bnew\\s+(?:WebSocket|EventSource)|\\baxios(?:\\.\\w+)?|\\.open)\\s*\\(\\s*(?:[\"'`][A-Za-z]{3,7}[\"'`]\\s*,\\s*)?(?:[\"'`]((?:https?|wss?)://[^\"'`\\s]+)|(?:`\\$\\{\\s*)?([A-Za-z_$][\\w$]*))")
	address = regexp.MustCompile("([A-Za-z_$][\\w$]*)\\s*=\\s*[\"'`]((?:https?|wss?)://[^\"'`\\s]+)")
)

// Needs reads a page's code for what it uses from the internet while it runs. Files that
// could not be saved are known from MakeOffline and aren't listed again.
func Needs(root string) []library.Need {
	w := &walker{}
	left := maxCode
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != root && skip(d.Name()) || d.Name() == OfflineDir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		isJS := ext == ".js" || ext == ".mjs"
		if !d.Type().IsRegular() || left <= 0 || !isJS && !isHTML(p) {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		data, _ := io.ReadAll(io.LimitReader(f, int64(left)))
		left -= len(data)
		if isJS {
			w.code.Write(data)
			w.code.WriteByte('\n')
		} else {
			w.html(data, "")
		}
		return nil
	})
	code := w.code.String()
	var out []library.Need
	for _, u := range w.embeds {
		out = AddNeed(out, "embed", u)
	}
	named := map[string]string{}
	for _, m := range address.FindAllStringSubmatch(code, -1) {
		named[m[1]] = m[2]
	}
	for _, m := range request.FindAllStringSubmatch(code, -1) {
		u := m[1]
		if u == "" {
			u = named[m[2]]
		}
		out = AddNeed(out, "data", u)
	}
	if claudeUse.MatchString(code) {
		out = append(out, library.Need{Kind: "claude", Hosts: []string{}})
	}
	return out
}

// AddNeed notes the site of an address, unless it is on this computer or the local network.
func AddNeed(list []library.Need, kind, ref string) []library.Need {
	if strings.HasPrefix(ref, "//") {
		ref = "https:" + ref
	}
	if rest, ok := strings.CutPrefix(ref, "ws"); ok { // ws: and wss: are http: and https: underneath
		ref = "http" + rest
	}
	u, err := url.Parse(ref)
	if err != nil || !fetchable(u) {
		return list
	}
	return library.MergeNeeds(list, []library.Need{{Kind: kind, Hosts: []string{strings.ToLower(u.Hostname())}}})
}
