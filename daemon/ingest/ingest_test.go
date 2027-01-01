package ingest

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cdn map[string]string

func (c cdn) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := c[r.URL.String()]
	res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	if !ok {
		res.StatusCode = 404
	}
	return res, nil
}

func TestMakeOffline(t *testing.T) {
	dir := t.TempDir()
	page := `<!doctype html><title>A &amp; B</title>
<link rel=stylesheet href="https://fonts.googleapis.com/css2?family=A&amp;display=swap">
<script src="https://cdn.test.com/lib.js" integrity="sha384-x" crossorigin></script>
<script type="importmap">{"imports":{"react":"https://esm.sh/react@19"}}</script>
<script type="module">import React from "react"; import x from 'https://esm.sh/x'; const s = "https://api.test.com/v1"</script>
<style>body{background:url(https://cdn.test.com/bg.png)}</style>
<img src="http://192.168.1.1/x.png"><a href="https://example.com">keep   this</a>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	left, err := makeOffline(context.Background(), dir, &http.Client{Transport: cdn{
		"https://fonts.googleapis.com/css2?family=A&display=swap": "@font-face{src:url(https://fonts.gstatic.com/a.woff2)}",
		"https://fonts.gstatic.com/a.woff2":                       "FONT",
		"https://cdn.test.com/lib.js":                             "lib",
		"https://cdn.test.com/bg.png":                             "PNG",
		"https://esm.sh/react@19":                                 `export*from"/react@19/es/react.mjs";import "https://esm.sh/x"`,
		"https://esm.sh/react@19/es/react.mjs":                    `export default 1`,
		"https://esm.sh/x":                                        `import "https://esm.sh/react@19"`, // a cycle
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "http://192.168.1.1/x.png" {
		t.Fatalf("left: %v", left)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	s := string(out)
	for _, bad := range []string{"fonts.googleapis", "cdn.test.com", "esm.sh"} {
		if strings.Contains(s, bad) {
			t.Errorf("still has %s:\n%s", bad, s)
		}
	}
	for _, good := range []string{`from "react"`, "https://api.test.com/v1", "keep   this", `href="https://example.com"`, `integrity="sha384-x"`, `"react":"./_offline/`} {
		if !strings.Contains(s, good) {
			t.Errorf("lost %s:\n%s", good, s)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, OfflineDir, "*"))
	if len(files) != 7 {
		t.Errorf("files: %v", files)
	}
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "https://") || strings.Contains(string(b), `"/`) {
			t.Errorf("%s: %s", f, b)
		}
	}
}

func TestZip(t *testing.T) {
	make := func(names ...string) string {
		f, err := os.Create(filepath.Join(t.TempDir(), "a.zip"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		z := zip.NewWriter(f)
		for _, n := range names {
			w, _ := z.Create(n)
			_, _ = w.Write([]byte("<title>Zip</title>"))
		}
		z.Close()
		return f.Name()
	}
	dst := filepath.Join(t.TempDir(), "out")
	info, err := CopyPath(t.Context(), make("__MACOSX/x", "site/index.html", "site/a/b.js"), dst)
	if err != nil || info.Title != "Zip" || info.Files != 2 {
		t.Fatal(info, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "a", "b.js")); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyPath(t.Context(), make("../evil.html"), filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("unsafe zip accepted")
	}
	if _, err := CopyPath(t.Context(), make("notes.txt"), filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("zip without a page accepted")
	}
}

func TestTextLeavesOutStyles(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.html")
	page := `<title>Short</title><style>h1{color:teal}</style><h1>Hello</h1><script>draw("drawn words")</script>`
	if err := os.WriteFile(f, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Text(f); got != `Short Hello draw("drawn words")` {
		t.Fatal(got)
	}
}
