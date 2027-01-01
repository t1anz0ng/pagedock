// Package ingest turns HTML, files, folders and zips into a self-contained page folder.
package ingest

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

const (
	maxFiles = 20000
	maxBytes = 2 << 30
)

// Info describes a page folder.
type Info struct {
	Root      string   `json:"root"`
	Entry     string   `json:"entry"`
	Title     string   `json:"title"`
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	Externals []string `json:"externals"`
	// Meta holds <meta name="pagedock:..."> values, without the prefix.
	Meta map[string]string `json:"meta"`
}

func isHTML(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm", ".xhtml", ".svg":
		return true
	}
	return false
}

func skip(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "__MACOSX"
}

type budget struct {
	files int
	bytes int64
}

func (b *budget) add(r io.Reader, dst string) error {
	if b.files++; b.files > maxFiles {
		return library.Errorf("That has more than %d files. Choose the built output folder instead.", maxFiles)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxBytes-b.bytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if b.bytes += n; err == nil && b.bytes > maxBytes {
		err = library.Errorf("That is larger than 2 GB.")
	}
	return err
}

func (b *budget) addFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return b.add(f, dst)
}

func (b *budget) addDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != src && skip(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// Symlinks are left out so a page can't pull in files from outside its folder.
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		return b.addFile(p, filepath.Join(dst, rel))
	})
}

func (b *budget) addZip(src, dst string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return library.Errorf("That zip file can't be opened.")
	}
	defer z.Close()
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if !f.Mode().IsRegular() || strings.HasSuffix(name, "/") || slices.ContainsFunc(strings.Split(name, "/"), skip) {
			continue
		}
		if !filepath.IsLocal(name) {
			return library.Errorf("That zip contains an unsafe path: %s", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return library.Errorf("That zip file is damaged or has a password.")
		}
		err = b.add(r, filepath.Join(dst, filepath.FromSlash(name)))
		r.Close()
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CopyHTML writes one HTML document into dst. React code becomes a page first.
func CopyHTML(ctx context.Context, html, dst string) (Info, error) {
	if code := reactCode(html); code != "" {
		if err := writeReact(ctx, downloads(), code, "source.tsx", dst); err != nil {
			return Info{}, err
		}
		return Inspect(dst)
	}
	if !strings.Contains(html, "<") {
		return Info{}, library.Errorf("That text isn't HTML.")
	}
	var b budget
	if isTemplate([]byte(html), "", false) {
		return Info{}, (&project{}).unbuilt()
	}
	if err := b.add(strings.NewReader(html), filepath.Join(dst, "index.html")); err != nil {
		return Info{}, err
	}
	return Inspect(dst)
}

// CopyPath copies a file, folder or zip into dst, which must be empty or missing. React code becomes a page.
func CopyPath(ctx context.Context, src, dst string) (Info, error) {
	return copyPath(ctx, downloads(), src, dst)
}

func copyPath(ctx context.Context, client *http.Client, src, dst string) (Info, error) {
	st, err := os.Stat(src)
	if err != nil {
		return Info{}, library.Errorf("%s can't be read. Check that it still exists.", filepath.Base(src))
	}
	var b budget
	ext := strings.ToLower(filepath.Ext(src))
	switch {
	case st.IsDir():
		if err := Check(src); err != nil {
			return Info{}, err
		}
		root, _, err := findRoot(src)
		if err != nil {
			return Info{}, err
		}
		if err := b.addDir(root, dst); err != nil {
			return Info{}, err
		}
	case ext == ".zip":
		if err := b.addZip(src, dst); err != nil {
			return Info{}, err
		}
		if err := Check(dst); err != nil {
			return Info{}, err
		}
	case isComponentFile(src):
		if st.Size() > maxAsset {
			return Info{}, library.Errorf("%s is too large.", filepath.Base(src))
		}
		code, err := os.ReadFile(src)
		if err != nil {
			return Info{}, err
		}
		if err := writeReact(ctx, client, string(code), "source"+ext, dst); err != nil {
			return Info{}, err
		}
	case isHTML(src):
		name := "index.html"
		if ext == ".svg" {
			name = "index.svg"
		}
		if err := b.addFile(src, filepath.Join(dst, name)); err != nil {
			return Info{}, err
		}
		if page, err := os.ReadFile(filepath.Join(dst, name)); err == nil && isTemplate(page, "", false) {
			return Info{}, (&project{}).unbuilt()
		}
		// Browsers save "page.html" with its assets in "page_files".
		side := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + "_files"
		if s, err := os.Stat(filepath.Join(filepath.Dir(src), side)); err == nil && s.IsDir() {
			if err := b.addDir(filepath.Join(filepath.Dir(src), side), filepath.Join(dst, side)); err != nil {
				return Info{}, err
			}
		}
	default:
		return Info{}, library.Errorf("%s isn't a page. Add an HTML or React file, a folder or a zip.", filepath.Base(src))
	}
	info, err := Inspect(dst)
	if err != nil {
		return Info{}, err
	}
	if info.Root != dst { // the page was wrapped in a folder: lift it to the top
		tmp := dst + ".lift"
		if err := os.Rename(info.Root, tmp); err != nil {
			return Info{}, err
		}
		if err := os.RemoveAll(dst); err != nil {
			return Info{}, err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return Info{}, err
		}
	}
	if err := renewReact(ctx, client, dst); err != nil {
		return Info{}, err
	}
	return Inspect(dst)
}

// outputs are the folders that build tools write pages into.
var outputs = []string{"dist", "build", "out", "public", "www"}

// IsOutput reports whether a folder has the name of build output.
func IsOutput(dir string) bool { return slices.Contains(outputs, filepath.Base(dir)) }

// findRoot locates the folder that holds the page and its entry file.
func findRoot(dir string) (root, entry string, err error) {
	for range 6 {
		list, err := os.ReadDir(dir)
		if err != nil {
			return "", "", library.Errorf("%s can't be read. Check that PageDock may open it.", filepath.Base(dir))
		}
		var pages, dirs []string
		for _, e := range list {
			if skip(e.Name()) {
				continue
			}
			if e.IsDir() {
				dirs = append(dirs, e.Name())
			} else if isHTML(e.Name()) {
				pages = append(pages, e.Name())
			}
		}
		// A project's index.html is often only a template, so prefer built output beside it.
		_, pkgErr := os.Stat(filepath.Join(dir, "package.json"))
		hasIndex := slices.Contains(pages, "index.html")
		if !hasIndex || pkgErr == nil {
			for _, out := range outputs {
				if _, err := os.Stat(filepath.Join(dir, out, "index.html")); err == nil {
					return filepath.Join(dir, out), "index.html", nil
				}
			}
		}
		if hasIndex {
			return dir, "index.html", nil
		}
		if len(pages) > 0 {
			return dir, pages[0], nil
		}
		if len(dirs) != 1 {
			break
		}
		dir = filepath.Join(dir, dirs[0])
	}
	return "", "", library.Errorf("No HTML page was found in there.")
}

// Inspect describes a page folder without changing it.
func Inspect(dir string) (Info, error) {
	root, entry, err := findRoot(dir)
	if err != nil {
		return Info{}, err
	}
	info := Info{Root: root, Entry: entry}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != root && skip(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			info.Files++
			if st, err := d.Info(); err == nil {
				info.Bytes += st.Size()
			}
			if info.Files > maxFiles {
				return filepath.SkipAll
			}
		}
		return nil
	})
	data, err := os.ReadFile(filepath.Join(root, entry))
	if err != nil {
		return Info{}, library.Errorf("%s can't be read.", entry)
	}
	if !bytes.Contains(data, []byte("<")) {
		return Info{}, library.Errorf("%s is empty or isn't HTML.", entry)
	}
	w := &walker{meta: map[string]string{}}
	w.html(data, "")
	info.Title, info.Externals, info.Meta = w.title, w.left(), w.meta
	return info, nil
}
