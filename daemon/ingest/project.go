package ingest

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// App builders hand out the source of a project. Its index.html is often only a template, which stays
// blank in a browser until the project is built. PageDock doesn't build it, because that runs code of the project.

// frameworks are packages that only make pages when the project is built.
var frameworks = []string{"next", "nuxt", "vite", "react-scripts", "@vue/cli-service", "@angular/core", "astro", "@sveltejs/kit", "gatsby", "parcel", "webpack", "@tanstack/react-start", "@remix-run/react", "@react-router/dev", "expo"}

// sourceFile are scripts that no browser can run.
var sourceFile = []string{".jsx", ".tsx", ".ts", ".mts", ".vue", ".svelte"}

var (
	// Build tools fill these in.
	placeholder = regexp.MustCompile(`%PUBLIC_URL%|<%=\s*(?:BASE_URL|htmlWebpackPlugin)`)
	anyImport   = regexp.MustCompile(`(?m)^\s*(?:import|export)\s*(?:[\w*{$][^;'"]*?\bfrom\s*)?["']([^"'\n]+)["']`)
)

type project struct {
	dir  string
	uses []string // frameworks
}

// findProject looks for a package.json where findRoot looks for a page.
func findProject(dir string) *project {
	for range 6 {
		if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var pkg struct {
				Dependencies, DevDependencies map[string]any
			}
			_ = json.Unmarshal(data, &pkg)
			p := &project{dir: dir}
			for _, f := range frameworks {
				if pkg.Dependencies[f] != nil || pkg.DevDependencies[f] != nil {
					p.uses = append(p.uses, f)
				}
			}
			return p
		}
		list, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var dirs []string
		for _, e := range list {
			if e.IsDir() && !skip(e.Name()) {
				dirs = append(dirs, e.Name())
			}
		}
		if len(dirs) != 1 {
			return nil
		}
		dir = filepath.Join(dir, dirs[0])
	}
	return nil
}

func (p *project) unbuilt() error {
	if slices.Contains(p.uses, "next") {
		return library.Errorf("This is the source of a Next.js project, so it would stay blank. Build it with output: \"export\" first and add its out folder, or ask the AI for one HTML file.")
	}
	return library.Errorf("This is the source of a project, so it would stay blank. Build it first and add the folder that makes, such as dist, or ask the AI for one HTML file.")
}

// Check says why a folder can't be shown as a page, or returns nil. Pages that are in the library already are never checked.
func Check(dir string) error {
	root, entry, err := findRoot(dir)
	p := findProject(dir)
	if err != nil {
		switch {
		case p != nil:
			return p.unbuilt()
		case holdsComponents(dir):
			return library.Errorf("This folder holds React code, but no page. Add the .jsx or .tsx file itself, or ask the AI for one HTML file.")
		}
		return err
	}
	if p != nil && len(p.uses) > 0 {
		switch {
		case root == p.dir && entry != "index.html": // some other file that happens to be there
			return p.unbuilt()
		case root == filepath.Join(p.dir, "public") && !slices.Contains(p.uses, "gatsby"): // files that the build copies
			return p.unbuilt()
		}
	}
	data, err := os.ReadFile(filepath.Join(root, entry))
	if err != nil {
		return library.Errorf("%s can't be read.", entry)
	}
	if isTemplate(data, root, p != nil && p.dir == root) {
		if p == nil {
			p = &project{}
		}
		return p.unbuilt()
	}
	return nil
}

// isTemplate reports whether a page loads code that a browser can't run. In a project, that includes
// packages that are asked for by name.
func isTemplate(page []byte, root string, inProject bool) bool {
	var modules []string
	mapped, source, words, in := false, false, 0, ""
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.TextToken:
			if !slices.Contains([]string{"script", "style", "title", "noscript"}, in) {
				words += len(bytes.Fields(z.Text()))
			}
			continue
		case html.EndTagToken:
			in = ""
			continue
		case html.StartTagToken, html.SelfClosingTagToken:
		default:
			continue
		}
		t := z.Token()
		in = t.Data
		src, kind := "", ""
		for _, a := range t.Attr {
			if placeholder.MatchString(a.Val) {
				source = true
			}
			switch a.Key {
			case "src":
				src = strings.TrimSpace(a.Val)
			case "type":
				kind = strings.ToLower(strings.TrimSpace(a.Val))
			}
		}
		if t.Data != "script" {
			continue
		}
		mapped = mapped || kind == "importmap"
		if kind != "module" || src == "" || external(src) {
			continue
		}
		u, err := url.Parse(src)
		if err != nil {
			continue
		}
		source = source || slices.Contains(sourceFile, strings.ToLower(path.Ext(u.Path)))
		modules = append(modules, path.Clean("/"+u.Path))
	}
	if source && (inProject || words < 30) { // outside a project, a page that says something is shown as it is
		return true
	}
	return inProject && !mapped && needsBuild(root, modules)
}

// needsBuild follows a page's own modules and looks for imports that only a build tool understands.
func needsBuild(root string, modules []string) bool {
	seen := map[string]bool{}
	for len(modules) > 0 && len(seen) < 200 {
		at := modules[0]
		modules = modules[1:]
		if seen[at] {
			continue
		}
		seen[at] = true
		f, err := os.Open(filepath.Join(root, filepath.FromSlash(at)))
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(f, 1<<20))
		f.Close()
		for _, m := range anyImport.FindAllSubmatch(data, -1) {
			ref := string(m[1])
			if external(ref) {
				continue
			}
			if !strings.HasPrefix(ref, ".") && !strings.HasPrefix(ref, "/") {
				return true
			}
			ext := strings.ToLower(path.Ext(ref))
			if slices.Contains(sourceFile, ext) || ext == ".css" || ext == ".svg" || ext == ".png" {
				return true
			}
			if !strings.HasPrefix(ref, "/") {
				ref = path.Join(path.Dir(at), ref)
			}
			modules = append(modules, path.Clean(ref))
		}
	}
	return false
}

func holdsComponents(dir string) bool {
	found, seen := false, 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != dir && skip(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if seen++; isComponentFile(p) && d.Type().IsRegular() || seen > maxFiles {
			found = seen <= maxFiles
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
