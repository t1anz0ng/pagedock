package ingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// OfflineDir holds the web assets saved next to a page.
const OfflineDir = "_offline"

const (
	maxAsset  = 25 << 20
	maxAssets = 400
)

var (
	cssRef = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]+)"|'([^']+)'|([^'")\s]+))\s*\)|@import\s+(?:"([^"]+)"|'([^']+)')`)
	jsRef  = regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*\(?\s*)(?:"([^"\n]+)"|'([^'\n]+)')`)
	mapRef = regexp.MustCompile(`:\s*"(https?://[^"]+)"`)
)

type kind int

const (
	raw kind = iota
	css
	script
	module
)

// walker finds the web addresses a page loads. With a client it also saves them and rewrites the page.
type walker struct {
	ctx    context.Context
	client *http.Client
	dir    string

	saved    map[string]string // address to file name; "" when it failed
	external []string
	locals   []string        // the page's own files that it loads
	embeds   []string        // pages shown inside the page
	code     strings.Builder // inline scripts
	title    string
	meta     map[string]string
}

// MakeOffline saves the CDN files that the pages in dir load, and returns the addresses it could not save.
func MakeOffline(ctx context.Context, dir string) ([]string, error) {
	return makeOffline(ctx, dir, downloads())
}

func downloads() *http.Client {
	return &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || !fetchable(r.URL) {
			return fmt.Errorf("refused redirect")
		}
		return nil
	}}
}

func makeOffline(ctx context.Context, dir string, client *http.Client) ([]string, error) {
	w := &walker{ctx: ctx, client: client, dir: dir, saved: map[string]string{}}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == OfflineDir {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() || !isHTML(p) || strings.EqualFold(filepath.Ext(p), ".svg") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || len(data) > maxAsset {
			return err
		}
		rel, _ := filepath.Rel(filepath.Dir(p), filepath.Join(dir, OfflineDir))
		out := w.html(data, filepath.ToSlash(rel)+"/")
		if bytes.Equal(out, data) {
			return nil
		}
		if sealed(data) {
			out = seal(out)
		}
		return os.WriteFile(p, out, 0o644)
	})
	return w.left(), err
}

func (w *walker) left() []string {
	out := []string{}
	for _, u := range w.external {
		if w.saved[u] == "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func external(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "//")
}

// html walks a document. Everything it does not rewrite is passed through byte for byte.
func (w *walker) html(data []byte, prefix string) []byte {
	var out bytes.Buffer
	z := html.NewTokenizer(bytes.NewReader(data))
	in, inType := "", ""
	for {
		tt := z.Next()
		text := bytes.Clone(z.Raw()) // Token() may change the buffer
		if tt == html.ErrorToken {
			out.Write(text)
			return out.Bytes()
		}
		switch tt {
		case html.TextToken:
			switch {
			case in == "title" && w.title == "":
				w.title = strings.Join(strings.Fields(stdhtml.UnescapeString(string(text))), " ")
			case in == "style":
				text = w.css(text, nil, prefix)
			case in == "script" && inType == "module":
				text = w.js(text, nil, prefix)
			case in == "script" && inType == "importmap":
				text = w.importMap(text, prefix)
			case in == "script" && strings.Contains(inType, "babel"): // JSX that is compiled in the browser
				text = w.js(text, nil, prefix)
			}
			if in == "script" {
				w.code.Write(text)
				w.code.WriteByte('\n')
			}
		case html.EndTagToken:
			in = ""
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			attr := map[string]string{}
			for _, a := range t.Attr {
				attr[a.Key] = a.Val
			}
			if tt == html.StartTagToken {
				in, inType = t.Data, strings.ToLower(attr["type"])
			}
			text = w.tag(text, t.Data, attr, prefix)
		}
		out.Write(text)
	}
}

func (w *walker) tag(text []byte, name string, attr map[string]string, prefix string) []byte {
	replace := func(key string, k kind) {
		val := strings.TrimSpace(attr[key])
		if !external(val) {
			if val != "" && !strings.Contains(strings.SplitN(val, "/", 2)[0], ":") && !strings.HasPrefix(val, "#") {
				w.locals = append(w.locals, val)
			}
			return
		}
		file := w.fetch(val, k)
		if file == "" {
			return
		}
		for _, old := range []string{attr[key], stdhtml.EscapeString(attr[key]), strings.ReplaceAll(attr[key], "&", "&amp;")} {
			if bytes.Contains(text, []byte(old)) {
				text = bytes.Replace(text, []byte(old), []byte(prefix+file), 1)
				break
			}
		}
		// Saved styles are rewritten, so the original checksum no longer matches.
		if sum := attr["integrity"]; sum != "" && k != script {
			text = bytes.Replace(text, []byte(sum), nil, 1)
		}
	}
	if val := attr["style"]; strings.Contains(val, "url(") {
		for _, m := range cssRef.FindAllStringSubmatch(val, -1) {
			attr["style url"] = m[1] + m[2] + m[3]
			replace("style url", raw)
		}
	}
	for _, part := range strings.Fields(attr["srcset"]) { // addresses and sizes, separated by commas
		if attr["srcset url"] = strings.TrimSuffix(part, ","); external(attr["srcset url"]) {
			replace("srcset url", raw)
		}
	}
	switch name {
	case "iframe", "embed", "object":
		for _, key := range []string{"src", "data"} {
			if external(attr[key]) {
				w.embeds = append(w.embeds, attr[key])
			}
		}
	case "image": // in an inline SVG
		replace("href", raw)
		replace("xlink:href", raw)
	case "script":
		if strings.EqualFold(attr["type"], "module") {
			replace("src", module)
		} else {
			replace("src", script)
		}
	case "link":
		rel := strings.Fields(strings.ToLower(attr["rel"]))
		switch {
		case slices.Contains(rel, "stylesheet"):
			replace("href", css)
		case slices.Contains(rel, "modulepreload"):
			replace("href", module)
		case slices.Contains(rel, "icon"), slices.Contains(rel, "apple-touch-icon"):
			if external(strings.TrimSpace(attr["href"])) { // a missing icon isn't worth a warning
				replace("href", raw)
			}
		}
	case "meta":
		if key, ok := strings.CutPrefix(strings.ToLower(attr["name"]), "pagedock:"); ok && w.meta != nil {
			w.meta[key] = strings.TrimSpace(attr["content"])
		}
	case "img", "source", "video", "audio":
		replace("src", raw)
		if attr["poster"] != "" {
			replace("poster", raw)
		}
	}
	return text
}

// rewrite replaces each captured address that save accepts.
func rewrite(re *regexp.Regexp, text []byte, save func(string) string) []byte {
	var out bytes.Buffer
	last := 0
	for _, m := range re.FindAllSubmatchIndex(text, -1) {
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 {
				continue
			}
			if r := save(string(text[m[g]:m[g+1]])); r != "" {
				out.Write(text[last:m[g]])
				out.WriteString(r)
				last = m[g+1]
			}
		}
	}
	out.Write(text[last:])
	return out.Bytes()
}

// resolve returns an absolute address, or "" when ref is local to the page or not an address.
func resolve(ref string, base *url.URL, bare bool) string {
	if base == nil {
		if external(ref) {
			return ref
		}
		return ""
	}
	if strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "#") || (bare && !external(ref) && !strings.HasPrefix(ref, "/") && !strings.HasPrefix(ref, ".")) {
		return ""
	}
	u, err := base.Parse(ref)
	if err != nil {
		return ""
	}
	return u.String()
}

func (w *walker) css(text []byte, base *url.URL, prefix string) []byte {
	return rewrite(cssRef, text, func(ref string) string {
		u := resolve(ref, base, false)
		if u == "" {
			return ""
		}
		k := raw
		if p, err := url.Parse(u); err == nil && (strings.HasSuffix(p.Path, ".css") || strings.Contains(p.Host, "fonts.googleapis.com")) {
			k = css
		}
		if f := w.fetch(u, k); f != "" {
			return prefix + f
		}
		if base != nil {
			return u // a relative address inside a saved file would break
		}
		return ""
	})
}

func (w *walker) js(text []byte, base *url.URL, prefix string) []byte {
	if prefix != "" && !strings.HasPrefix(prefix, ".") {
		prefix = "./" + prefix
	}
	return rewrite(jsRef, text, func(ref string) string {
		u := resolve(ref, base, true)
		if u == "" {
			return ""
		}
		if f := w.fetch(u, module); f != "" {
			return prefix + f
		}
		if base != nil {
			return u
		}
		return ""
	})
}

func (w *walker) importMap(text []byte, prefix string) []byte {
	return rewrite(mapRef, text, func(ref string) string {
		if strings.HasSuffix(ref, "/") { // a prefix mapping names no single file
			w.external = append(w.external, ref)
			return ""
		}
		if f := w.fetch(ref, module); f != "" {
			if !strings.HasPrefix(prefix, ".") {
				return "./" + prefix + f
			}
			return prefix + f
		}
		return ""
	})
}

// fetchable refuses addresses on this computer or the local network.
func fetchable(u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	return strings.Contains(h, ".") && !strings.HasSuffix(h, ".local") && !strings.HasSuffix(h, ".localhost")
}

// fetch saves an address into OfflineDir and returns its file name, or "" when it was not saved.
func (w *walker) fetch(ref string, k kind) string {
	if strings.HasPrefix(ref, "//") {
		ref = "https:" + ref
	}
	if f, ok := w.saved[ref]; ok {
		return f
	}
	w.external = append(w.external, ref)
	if w.client == nil || len(w.saved) >= maxAssets {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || !fetchable(u) {
		return ""
	}
	sum := sha256.Sum256([]byte(ref))
	base := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(path.Base(u.Path), "-")
	ext := strings.ToLower(path.Ext(base))
	base = strings.Trim(strings.TrimSuffix(base, path.Ext(base)), ".-")
	if len(base) > 40 {
		base = base[:40]
	}
	stem := hex.EncodeToString(sum[:5])
	if base != "" {
		stem += "-" + base
	}
	switch k {
	case css:
		ext = ".css"
	case script, module:
		ext = ".js"
	}
	// Recorded before reading the body so that modules that import each other terminate.
	w.saved[ref] = stem + ext
	body, ctype, err := w.get(u)
	if err != nil {
		w.saved[ref] = ""
		return ""
	}
	if ext == "" {
		if e, _ := mime.ExtensionsByType(ctype); len(e) > 0 {
			ext = e[0]
		}
		w.saved[ref] = stem + ext
	}
	switch k {
	case css:
		body = w.css(body, u, "")
	case module:
		body = w.js(body, u, "./")
	}
	dst := filepath.Join(w.dir, OfflineDir, stem+ext)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
		err = os.WriteFile(dst, body, 0o644)
	}
	if err != nil {
		w.saved[ref] = ""
	}
	return w.saved[ref]
}

func (w *walker) get(u *url.URL) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(w.ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	// Font services choose the file format from the browser name.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15")
	res, err := w.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAsset+1))
	if err == nil && len(body) > maxAsset {
		err = fmt.Errorf("too large")
	}
	return body, strings.Split(res.Header.Get("Content-Type"), ";")[0], err
}

// Text returns the searchable text of an HTML file.
func Text(file string) string {
	if name := ReactSource(filepath.Dir(file)); name != "" && filepath.Base(file) == "index.html" {
		code, _ := os.ReadFile(filepath.Join(filepath.Dir(file), name)) // the page itself is mostly React
		return strings.Join(strings.Fields(string(code)), " ")
	}
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, 2<<20))
	var out, code strings.Builder
	z := html.NewTokenizer(bytes.NewReader(data))
	in := ""
	for {
		switch z.Next() {
		case html.ErrorToken:
			s := strings.Join(strings.Fields(out.String()), " ")
			if len(s) < 200 { // script-rendered pages keep their words in the code
				s += " " + strings.Join(strings.Fields(code.String()), " ")
			}
			return s
		case html.StartTagToken:
			n, _ := z.TagName()
			in = string(n)
		case html.EndTagToken:
			in = ""
		case html.TextToken:
			switch in {
			case "style":
			case "script":
				code.Write(z.Text())
				code.WriteByte(' ')
			default:
				out.Write(z.Text())
				out.WriteByte(' ')
			}
		}
	}
}
