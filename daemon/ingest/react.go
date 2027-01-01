package ingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// AI chats often answer with one React component instead of a page. This file turns such code into an
// index.html that works without internet. React and Tailwind come with PageDock. Other libraries are
// downloaded once, while the page is made, and only the parts that are used go into it.
// The original code stays beside the page, and the page is made again when that file changes.

// web holds the production files of React and Tailwind, as their makers publish them.
//
//go:embed web
var web embed.FS

var ownModules = map[string]string{
	"react":                 "react.production.js",
	"react/jsx-runtime":     "react-jsx-runtime.production.js",
	"react/jsx-dev-runtime": "react-jsx-runtime.production.js",
	"react-dom":             "react-dom.production.js",
	"react-dom/client":      "react-dom-client.production.js",
	"scheduler":             "scheduler.production.js",
}

// pinned are versions that the code of AI tools is usually written for. Other libraries use their newest one.
var pinned = map[string]string{
	"@react-three/drei":      "10",
	"@react-three/fiber":     "9",
	"framer-motion":          "12",
	"lucide-react":           "0.544.0", // later ones have no brand icons
	"motion":                 "12",
	"react-day-picker":       "9",
	"react-is":               "19",
	"react-resizable-panels": "3",
	"react-router-dom":       "6",
	"recharts":               "2.15.4",
	"tailwind-merge":         "3",
	"three":                  "0.180.0",
}

const (
	registry = "https://esm.sh/"
	// shadcn/ui is copied into projects as source, so its parts have no package. This commit is its version 3.0.0.
	shadcn = "https://cdn.jsdelivr.net/gh/shadcn-ui/ui@b34f3fdc4f44fe941c47a349d2deb3c3e587c4e2/apps/v4/registry/new-york-v4/"

	maxModules = 1000
	askHTML    = " Ask the AI for one HTML file instead."
	reactMeta  = "pagedock:react"
	sealMeta   = "pagedock:seal"
)

var (
	fence     = regexp.MustCompile("(?s)^```[\\w-]*[ \\t]*\\n(.*?)\\n?```$")
	htmlStart = regexp.MustCompile(`(?i)<(?:!doctype|html|head|body|script|style)\b`)
	// Code starts with one of these, before any HTML tag.
	codeStart = regexp.MustCompile(`(?m)^(?:import\s+(?:[\w*{][^;'"<]*?\sfrom\s*)?["'][^"'\n]+["']|export\s+(?:default|const|function|class)\b|(?:async\s+)?function\s+[A-Z]\w*\s*\(|(?:const|let|var)\s+[A-Z]\w*\s*(?::[^=\n]+)?=\s*(?:async\s*)?(?:\(|function\b|React\b|memo\b|forwardRef\b|\w+\s*=>)|(?:const|let|var)\s*\{[^}]*\}\s*=\s*React\b)`)
	isReact   = regexp.MustCompile(`["']react(?:-dom)?(?:/[\w-]+)?["']|\bReact\b|\buse(?:State|Effect|Memo|Ref|Reducer|Callback)\s*[(<]|\bclassName\s*=|(?:return|=>|\()\s*\(?\s*<(?:[A-Za-z][\w.]*|>)`)

	hasDefault = regexp.MustCompile(`(?m)(?:^|;)\s*export\s+default\b|\bexport\s*\{[^}]*\bas\s+default\b`)
	rendersIt  = regexp.MustCompile(`\b(?:createRoot|hydrateRoot)\s*\(|\bReactDOM\s*\.\s*render\s*\(`)
	rootID     = regexp.MustCompile(`getElementById\(\s*["'` + "`" + `]([\w-]+)`)
	component  = regexp.MustCompile(`(?m)^(?:export\s+)?(?:(?:async\s+)?function\s+|class\s+|(?:const|let|var)\s+)([A-Z]\w*)[^\n]*`)
	makesPart  = regexp.MustCompile(`^(?:export\s+)?(?:(?:async\s+)?function\b|class\b|(?:const|let|var)\s+\w+\s*(?::.+?)?=\s*(?:async\s*)?(?:\(|function\b|(?:React\s*\.\s*)?(?:memo|forwardRef)\b|\w+\s*=>))`)
	named      = regexp.MustCompile(`(?m)(?:^|;)\s*export\s+default\s+(?:async\s+)?(?:function\s+|class\s+)?([A-Z]\w*)`)
	heading    = regexp.MustCompile(`<h[12]\b[^>]*>\s*([^<>{}]+?)\s*</h[12]>`)
	words      = regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z])([A-Z][a-z])`)

	classList   = regexp.MustCompile("[\"'`\\s](?:flex|grid|(?:min-|max-)?[wh]-(?:full|screen|\\d+)|[pm][xytrbl]?-\\d+|gap-\\d+|text-(?:xs|sm|base|lg|\\d?xl|center)|font-(?:medium|semibold|bold)|rounded(?:-\\w+)?|(?:bg|text|border)-[a-z]+-\\d{2,3}|(?:sm|md|lg|hover|dark):[a-z-]+[\\w-]*)[\"'`\\s]")
	darkClass   = regexp.MustCompile("[\"'`\\s]dark[\"'`\\s]")
	opacity     = regexp.MustCompile(`(^|\s)((?:[\w\[\]&>.-]+:)*)(bg|text|border|ring|divide|placeholder)-opacity-(\d+)(?:\s|$)`)
	literal     = regexp.MustCompile("\"[^\"\\n]*\"|'[^'\\n]*'|`[^`]*`")
	shadcnColor = regexp.MustCompile(`@/components/ui/|\b(?:bg|text|border)-(?:background|foreground|card|muted|primary|secondary|accent|destructive)\b`)
	shadcnPart  = regexp.MustCompile(`^@/(?:registry/new-york-v4/|components/)?(ui|hooks)/([a-z0-9-]+)$`)
	ownAddress  = regexp.MustCompile(`^https://(?:esm\.sh|cdn\.skypack\.dev|esm\.run)/((?:react|react-dom|scheduler)(?:/[\w-]+)?)$`)
	noExport    = regexp.MustCompile(`^Import "([^"]+)" will always be undefined`)
	wantExport  = regexp.MustCompile(`^No matching export in "[^"]*" for import "([^"]+)"`)
)

// reactCode returns the code of a React component in pasted text, or "" when the text is something else.
func reactCode(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"))
	if m := fence.FindStringSubmatch(text); m != nil {
		text = strings.TrimSpace(m[1])
	}
	if strings.HasPrefix(text, "<") {
		return ""
	}
	at := codeStart.FindStringIndex(text)
	if at == nil || !isReact.MatchString(text) {
		return ""
	}
	if h := htmlStart.FindStringIndex(text); h != nil && h[0] < at[0] {
		return ""
	}
	return text
}

func isComponentFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".jsx" || ext == ".tsx"
}

func codeSum(code []byte) string {
	sum := sha256.Sum256(code)
	return hex.EncodeToString(sum[:8])
}

// ReactSource returns the name of the code that PageDock made the page in root from, or "". Changes belong in that file.
func ReactSource(root string) string {
	name, _ := reactSource(root)
	return name
}

func reactSource(root string) (name, sum string) {
	f, err := os.Open(filepath.Join(root, "index.html"))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	head := make([]byte, 2048) // the tag is the first one in pages that PageDock made
	n, _ := io.ReadFull(f, head)
	_, rest, ok := strings.Cut(string(head[:n]), `<meta name="`+reactMeta+`" content="`)
	if !ok {
		return "", ""
	}
	value, _, _ := strings.Cut(rest, `"`)
	name, sum, _ = strings.Cut(value, " ")
	if name != "source.jsx" && name != "source.tsx" {
		return "", ""
	}
	if _, err := os.Stat(filepath.Join(root, name)); err != nil {
		return "", ""
	}
	return name, sum
}

// writeReact makes a page from code, and keeps the code beside it.
func writeReact(ctx context.Context, client *http.Client, code, name, dir string) error {
	page, err := convert(ctx, client, code, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.html"), page, 0o644)
}

// failed remembers code that couldn't be converted, because a file in the Vault is tried again every few seconds.
var failed struct {
	sync.Mutex
	sum   string
	err   error
	until time.Time
}

// renewReact makes the page in dir again if its code was edited since.
func renewReact(ctx context.Context, client *http.Client, dir string) error {
	name, sum := reactSource(dir)
	if name == "" {
		return nil
	}
	code, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	now := codeSum(code)
	if now == sum {
		return nil
	}
	failed.Lock()
	known, until, last := failed.sum, failed.until, failed.err
	failed.Unlock()
	if known == now && time.Now().Before(until) {
		return last
	}
	if err = writeReact(ctx, client, string(code), name, dir); err != nil {
		failed.Lock()
		failed.sum, failed.err, failed.until = now, err, time.Now().Add(time.Minute)
		failed.Unlock()
	}
	return err
}

// builder answers what the code imports.
type builder struct {
	ctx    context.Context
	client *http.Client
	code   string

	mu      sync.Mutex
	problem error // the first one that has a plain explanation
	loaded  int
}

func (b *builder) fail(format string, a ...any) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.problem == nil {
		b.problem = library.Errorf(format, a...)
	}
	return b.problem
}

// convert returns a page that shows the component in code.
func convert(ctx context.Context, client *http.Client, code, name string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	b := &builder{ctx: ctx, client: client, code: plainOpacity(code)}
	id, entry := "root", `import "pagedock:code"`
	if rendersIt.MatchString(code) {
		if m := rootID.FindStringSubmatch(code); m != nil {
			id = m[1]
		}
	} else {
		if !hasDefault.MatchString(code) {
			part := mainPart(code)
			if part == "" {
				return nil, library.Errorf("That code has no React component to show." + askHTML)
			}
			b.code += "\nexport default " + part + ";\n"
		}
		entry = `import { createElement, isValidElement } from "react";
import { createRoot } from "react-dom/client";
import Part from "pagedock:code";
createRoot(document.getElementById("root"), { onUncaughtError(error) {
  console.error(error);
  const note = document.createElement("p");
  note.style.cssText = "font: 15px/1.5 system-ui; max-width: 560px; margin: 48px auto; padding: 0 24px";
  note.textContent = "This page stopped with an error: " + String(error && error.message || error).replace(/\.$/, "") + ". Ask the AI that wrote it to fix this.";
  document.body.append(note);
} }).render(isValidElement(Part) ? Part : createElement(Part));`
	}
	res := api.Build(api.BuildOptions{
		Stdin:             &api.StdinOptions{Contents: entry, Sourcefile: "page.js", Loader: api.LoaderJS},
		Bundle:            true,
		Outdir:            "/page",
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2022,
		JSX:               api.JSXAutomatic,
		MinifyWhitespace:  true,
		MinifySyntax:      true,
		MinifyIdentifiers: true,
		Define:            map[string]string{"process.env.NODE_ENV": `"production"`},
		Inject:            []string{"pagedock:globals"},
		TsconfigRaw:       "{}",
		LogLevel:          api.LogLevelSilent,
		Plugins:           []api.Plugin{{Name: "pagedock", Setup: b.setup}},
	})
	if b.problem != nil {
		return nil, b.problem
	}
	if err := ctx.Err(); err != nil {
		return nil, library.Errorf("Downloading the libraries of this React code took too long. Try again.")
	}
	if len(res.Errors) > 0 {
		return nil, explain(res.Errors[0], len(strings.Split(code, "\n")))
	}
	for _, w := range res.Warnings { // the page would stop when it gets there
		if m := noExport.FindStringSubmatch(w.Text); m != nil && w.Location != nil && strings.HasSuffix(w.Location.File, "pagedock:code") {
			return nil, missing(m[1], w.Location.LineText)
		}
	}
	var script, style string
	for _, f := range res.OutputFiles {
		if strings.HasSuffix(f.Path, ".css") {
			style += string(f.Contents)
		} else {
			script += string(f.Contents)
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"%s\" content=\"%s %s\">\n<meta name=\"%s\" content=\"\">\n", reactMeta, name, codeSum([]byte(code)), sealMeta)
	out.WriteString("<!-- PageDock made this page from " + name + ". Edit that file, not this one. -->\n")
	out.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&out, "<title>%s</title>\n", stdhtml.EscapeString(reactTitle(code)))
	if usesTailwind(code) {
		tailwind, err := web.ReadFile("web/tailwind.js")
		if err != nil {
			return nil, err
		}
		dark := ""
		if darkClass.MatchString(code) {
			dark = "@custom-variant dark (&:where(.dark, .dark *));\n"
		}
		theme := ""
		if shadcnColor.MatchString(code) {
			data, err := web.ReadFile("web/shadcn.css")
			if err != nil {
				return nil, err
			}
			theme = string(data)
		}
		out.WriteString("<style type=\"text/tailwindcss\">\n@import \"tailwindcss\";\n" + dark + tailwindBase + theme + "</style>\n")
		out.WriteString("<script>/*! tailwindcss | MIT License | https://tailwindcss.com */\n" + inline(string(tailwind)) + "</script>\n")
	}
	if style != "" {
		out.WriteString("<style>" + strings.ReplaceAll(style, "</style", `<\/style`) + "</style>\n")
	}
	fmt.Fprintf(&out, "</head>\n<body>\n<div id=\"%s\"></div>\n<script type=\"module\">%s</script>\n</body>\n</html>\n", id, inline(script))
	return seal([]byte(out.String())), nil
}

// A page that is made from code carries a seal: the sum of everything else in it. As long as it is right, nobody
// has edited the page by hand, so PageDock may replace it.
var sealTag = regexp.MustCompile(`<meta name="` + sealMeta + `" content="([0-9a-f]*)">`)

// sealAt finds the seal, which is at the start of a page.
func sealAt(page []byte) (from, to int, ok bool) {
	m := sealTag.FindSubmatchIndex(page[:min(len(page), 2048)])
	if m == nil {
		return 0, 0, false
	}
	return m[2], m[3], true
}

func seal(page []byte) []byte {
	from, to, ok := sealAt(page)
	if !ok {
		return page
	}
	rest := slices.Concat(page[:from], page[to:])
	return slices.Concat(page[:from], []byte(codeSum(rest)), page[to:])
}

func sealed(page []byte) bool {
	from, to, ok := sealAt(page)
	return ok && from < to && bytes.Equal(seal(page), page)
}

// AddSeal gives a page that 0.0.8 made from code the seal it doesn't have. The caller knows that nobody edited it.
func AddSeal(file string) error {
	page, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if _, _, ok := sealAt(page); ok {
		return nil
	}
	at := bytes.Index(page, []byte(`<meta name="`+reactMeta+`"`))
	if at < 0 {
		return nil
	}
	page = slices.Concat(page[:at], []byte(`<meta name="`+sealMeta+`" content="">`+"\n"), page[at:])
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, seal(page), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// Sealed reports whether a file is a page that PageDock made from code and that wasn't edited since.
func Sealed(file string) bool {
	page, err := os.ReadFile(file)
	return err == nil && sealed(page)
}

// inline makes code safe inside a script element. Both sequences only occur in strings and patterns.
func inline(js string) string {
	return strings.NewReplacer("</script", `<\/script`, "<!--", `\x3C!--`).Replace(js)
}

func (b *builder) setup(p api.PluginBuild) {
	p.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
		if strings.HasPrefix(a.Path, "pagedock:") {
			return api.OnResolveResult{Path: a.Path, Namespace: "own"}, nil
		}
		if a.Kind == api.ResolveCSSURLToken && (strings.HasPrefix(a.Path, "data:") || strings.HasPrefix(a.Path, "#")) {
			return api.OnResolveResult{Path: a.Path, External: true}, nil
		}
		base := ""
		if a.Namespace == "web" {
			base = a.Importer
		}
		ref := a.Path
		if (a.Kind == api.ResolveCSSURLToken || a.Kind == api.ResolveCSSImportRule) && !external(ref) && !strings.HasPrefix(ref, "/") {
			ref = "./" + ref // what a style names is always relative to it
		}
		address, own, err := b.find(ref, base)
		if err != nil {
			return api.OnResolveResult{}, err
		}
		if own == "react-dom" && a.Importer == "pagedock:code" {
			own = "pagedock:react-dom"
		}
		if own != "" {
			return api.OnResolveResult{Path: own, Namespace: "own", SideEffects: api.SideEffectsFalse}, nil
		}
		return api.OnResolveResult{Path: address, Namespace: "web"}, nil
	})
	p.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "own"}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
		text, loader := "", api.LoaderJS
		switch a.Path {
		case "pagedock:code":
			text, loader = b.code, api.LoaderTSX // reads JSX as well
		case "pagedock:globals":
			text = globals
		case "pagedock:react-dom":
			text = reactDOM
		case "pagedock:cn":
			text = `import { clsx } from "clsx"; import { twMerge } from "tailwind-merge"; export const cn = (...a) => twMerge(clsx(a));`
		default:
			data, err := web.ReadFile("web/" + ownModules[a.Path])
			if err != nil {
				return api.OnLoadResult{}, err
			}
			text = string(data)
		}
		return api.OnLoadResult{Contents: &text, Loader: loader}, nil
	})
	p.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "web"}, b.download)
}

// find says where an import comes from: an address on the web, or a module that PageDock has.
func (b *builder) find(ref, base string) (address, own string, err error) {
	if m := ownAddress.FindStringSubmatch(regexp.MustCompile(`@[\d.^~a-z-]+|\?.*$`).ReplaceAllString(ref, "")); m != nil && ownModules[m[1]] != "" {
		ref = m[1]
	}
	switch {
	case ownModules[ref] != "":
		return "", ref, nil
	case ref == "@/lib/utils", ref == "@/registry/new-york-v4/lib/utils":
		return "", "pagedock:cn", nil
	case external(ref):
		if strings.HasPrefix(ref, "//") {
			ref = "https:" + ref
		}
		if u, perr := url.Parse(ref); perr != nil || !fetchable(u) {
			return "", "", b.fail("This React code loads %s, which PageDock can't download."+askHTML, ref)
		}
		return ref, "", nil
	case shadcnPart.MatchString(ref):
		m := shadcnPart.FindStringSubmatch(ref)
		ext := ".tsx"
		if m[1] == "hooks" {
			ext = ".ts"
		}
		return shadcn + m[1] + "/" + m[2] + ext, "", nil
	case strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "."):
		if base != "" {
			u, perr := url.Parse(base)
			if perr == nil {
				u, perr = u.Parse(ref)
			}
			if perr == nil && fetchable(u) {
				return u.String(), "", nil
			}
		}
		return "", "", b.fail("This React code needs another file, %s. Ask the AI to put everything in one file.", ref)
	case strings.HasPrefix(ref, "@/"), strings.HasPrefix(ref, "~/"), strings.HasPrefix(ref, "#"):
		return "", "", b.fail("This React code needs another file, %s. Ask the AI to put everything in one file.", ref)
	case strings.HasPrefix(ref, "cursor/"):
		return "", "", b.fail("This is a Cursor canvas, which only works in Cursor." + askHTML)
	case ref == "next" || strings.HasPrefix(ref, "next/"):
		return "", "", b.fail("This React code needs Next.js (%s)."+askHTML, ref)
	}
	ref = strings.TrimPrefix(ref, "npm:")
	parts := strings.SplitN(ref, "/", 3)
	n := 1
	if strings.HasPrefix(ref, "@") {
		n = 2
	}
	if len(parts) < n {
		return "", "", b.fail("This React code loads %s, which PageDock can't find."+askHTML, ref)
	}
	pkg, rest := strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
	if v := pinned[pkg]; v != "" {
		pkg += "@" + v
	}
	if rest != "" {
		pkg += "/" + rest
	}
	// These have to be the same copy everywhere. Libraries then ask for them by name, which leads back here.
	return registry + pkg + "?external=react,react-dom,three,chart.js,leaflet&deps=react-is@19&target=es2022", "", nil
}

// libraryName is how the code calls what is at an address.
func libraryName(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	if strings.HasPrefix(address, shadcn) {
		return "@/components/" + strings.TrimSuffix(strings.TrimPrefix(address, shadcn), path.Ext(u.Path))
	}
	name := strings.TrimPrefix(u.Path, "/")
	if u.Host != "esm.sh" {
		return u.Host + "/" + name
	}
	if at := strings.LastIndex(name, "@"); at > 0 {
		end := strings.Index(name[at:], "/")
		if end < 0 {
			return name[:at]
		}
		return name[:at] + name[at+end:]
	}
	return name
}

func (b *builder) download(a api.OnLoadArgs) (api.OnLoadResult, error) {
	b.mu.Lock()
	b.loaded++
	over, stop := b.loaded > maxModules, b.problem
	b.mu.Unlock()
	if stop != nil {
		return api.OnLoadResult{}, stop
	}
	if over {
		return api.OnLoadResult{}, b.fail("This React code loads too many libraries." + askHTML)
	}
	u, err := url.Parse(a.Path)
	if err != nil {
		return api.OnLoadResult{}, err
	}
	w := &walker{ctx: b.ctx, client: b.client}
	body, ctype, err := w.get(u)
	if err != nil && b.ctx.Err() == nil && !notThere(err) { // one request in hundreds can fail
		time.Sleep(300 * time.Millisecond)
		body, ctype, err = w.get(u)
	}
	if err != nil {
		if b.ctx.Err() != nil {
			return api.OnLoadResult{}, err
		}
		if notThere(err) {
			return api.OnLoadResult{}, b.fail("This React code uses %s, which PageDock can't find."+askHTML, libraryName(a.Path))
		}
		return api.OnLoadResult{}, b.fail("This React code uses %s, which couldn't be downloaded. Check your internet connection and try again.", libraryName(a.Path))
	}
	text := string(body)
	res := api.OnLoadResult{Contents: &text, Loader: api.LoaderJS}
	switch ext := strings.ToLower(path.Ext(u.Path)); {
	case ext == ".tsx":
		res.Loader = api.LoaderTSX
	case ext == ".ts" && u.Host != "esm.sh":
		res.Loader = api.LoaderTS
	case ext == ".css" || ctype == "text/css":
		res.Loader = api.LoaderCSS
	case ext == ".json" && !strings.Contains(ctype, "javascript"):
		res.Loader = api.LoaderJSON
	case strings.HasPrefix(ctype, "image/"), strings.HasPrefix(ctype, "font/"), slices.Contains([]string{".woff", ".woff2", ".ttf", ".png", ".gif", ".jpg", ".svg"}, ext):
		res.Loader = api.LoaderDataURL
	}
	return res, nil
}

func notThere(err error) bool {
	return strings.HasPrefix(err.Error(), "404") || strings.HasPrefix(err.Error(), "400")
}

// explain turns a compiler message into what to do about it.
func explain(m api.Message, lines int) error {
	if want := wantExport.FindStringSubmatch(m.Text); want != nil && m.Location != nil {
		return missing(want[1], m.Location.LineText)
	}
	if m.Location == nil || !strings.HasSuffix(m.Location.File, "pagedock:code") {
		return library.Errorf("This React code couldn't be turned into a page: %s."+askHTML, strings.TrimSuffix(m.Text, "."))
	}
	if m.Location.Line >= lines || strings.Contains(m.Text, "end of file") {
		return library.Errorf("This React code stops too early. Copy all of it, or ask the AI for the complete code.")
	}
	return library.Errorf("This React code has an error on line %d: %s. Ask the AI to fix it.", m.Location.Line, strings.TrimSuffix(m.Text, "."))
}

func missing(name, line string) error {
	from := "one of its libraries"
	if m := regexp.MustCompile(`from\s*["']([^"']+)["']`).FindStringSubmatch(line); m != nil {
		from = m[1]
	}
	return library.Errorf("This React code uses “%s”, which %s doesn't have. Ask the AI to fix it.", name, from)
}

// mainPart picks the component to show when the code doesn't say: App, or else the last one.
func mainPart(code string) string {
	last := ""
	for _, m := range component.FindAllStringSubmatch(code, -1) {
		if !makesPart.MatchString(m[0]) {
			continue
		}
		if last = m[1]; last == "App" {
			break
		}
	}
	return last
}

func reactTitle(code string) string {
	if m := heading.FindStringSubmatch(code); m != nil {
		return strings.Join(strings.Fields(stdhtml.UnescapeString(m[1])), " ")
	}
	name := ""
	if m := named.FindStringSubmatch(code); m != nil {
		name = m[1]
	} else if !hasDefault.MatchString(code) {
		name = mainPart(code)
	}
	switch name {
	case "App", "Component", "Main", "Page", "Home", "Index", "Example", "Demo":
		return ""
	}
	return words.ReplaceAllString(name, "$1$3 $2$4")
}

func usesTailwind(code string) bool {
	return strings.Contains(code, "@/components/ui/") || len(classList.FindAllString(code, 2)) > 1
}

// plainOpacity writes bg-black bg-opacity-50 as bg-black/50, because Tailwind 4 only knows the second form.
func plainOpacity(code string) string {
	if !strings.Contains(code, "-opacity-") {
		return code
	}
	return literal.ReplaceAllStringFunc(code, func(s string) string {
		for range 20 {
			m := opacity.FindStringSubmatchIndex(s[1 : len(s)-1])
			if m == nil {
				break
			}
			in := s[1 : len(s)-1]
			prefix, kind, amount := in[m[4]:m[5]], in[m[6]:m[7]], in[m[8]:m[9]]
			rest := in[:m[2]] + " " + in[m[1]:]
			color := regexp.MustCompile(`(^|\s)(` + regexp.QuoteMeta(prefix+kind) + `-(?:black|white|[a-z]+-\d{2,3}|\[#\w+\]))(\s|$)`)
			s = s[:1] + color.ReplaceAllString(rest, "${1}${2}/"+amount+"${3}") + s[len(s)-1:]
		}
		return s
	})
}

// globals gives React and its hooks to code that uses them without an import, as some chats allow.
const globals = `import * as React from "react";
import * as ReactDOM from "pagedock:react-dom";
export { React, ReactDOM };
export { Fragment, createContext, forwardRef, memo, useCallback, useContext, useEffect, useId, useLayoutEffect, useMemo, useReducer, useRef, useState, useTransition } from "react";
export { createRoot } from "react-dom/client";`

// reactDOM adds what older code expects to find in react-dom.
const reactDOM = `import * as dom from "react-dom/client";
import * as rest from "react-dom";
export const { createPortal, flushSync } = rest;
export const { createRoot, hydrateRoot } = dom;
export const render = (element, place) => createRoot(place).render(element);
export default { ...rest, createRoot, hydrateRoot, render };`

// tailwindBase keeps defaults of Tailwind 3, which most code is written for.
const tailwindBase = `@layer base {
  *, ::after, ::before, ::backdrop, ::file-selector-button { border-color: var(--border, var(--color-gray-200, currentcolor)); }
  button:not(:disabled), [role="button"]:not(:disabled) { cursor: pointer; }
}
`
