package claudecache

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFind(t *testing.T) {
	dir := t.TempDir()
	const id, design = "044ca713-8fec-4db9-a1d2-f508c85cf0e8", "00000000-0000-4000-8000-000000000001"
	prefix := "1/0/_dk_https://claude.ai https://claude.ai "
	page := prefix + "https://" + id + ".frame.claudeusercontent.com/"
	var file string
	for key, body := range map[string]string{
		page + "_f/1797841992-3955/index.html": "<title>New</title>",
		page + "_f/1797841000-aaaa/index.html": "<title>Old</title>",
		page + "_f/1797841992-3955/img/a.png":  "PNG",
		page + "_f/1797841992-3955/":           "app shell",
		page + "_blob/abc":                     "upload",
		page + "_f/1797841992-3955/..%2Fx":     "outside",
		prefix + "https://claude.ai/api/list":  "private",
		prefix + "https://" + design + ".frame.claudeusercontent.com/_f/1797841000-b/project/Main.dc.html":            "<p>board",
		prefix + "https://" + design + ".frame.claudeusercontent.com/_f/1797841000-b/project/canvas.json":             `{"title":"Shop","boards":{"Main.dc.html":{"title":"Checkout"}}}`,
		prefix + "https://" + design + ".frame.claudeusercontent.com/_f/1797841000-b/artifact-type/dc-runtime.js":     "code",
		prefix + "https://evil.example/https://" + id + ".frame.claudeusercontent.com.evil.example/_f/1-a/index.html": "no",
		"1/0/_dk_x https://evil.example/?https://" + id + ".frame.claudeusercontent.com/_f/1899999999-a/index.html":   "no",
	} {
		f, err := WriteForTest(dir, key, body)
		if err != nil {
			t.Fatal(err)
		}
		if body == "<title>New</title>" {
			file = f
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "0123456789abcdef_0"), []byte("short"), 0o600)
	var s Scanner
	var list []Artifact
	for range 2 { // the second time from memory
		err := s.Scan(context.Background(), []string{dir, filepath.Join(dir, "missing")}, func(p Progress) { list = p.Artifacts })
		if err != nil || len(list) != 2 {
			t.Fatalf("%v %+v", err, list)
		}
	}
	a := list[0]
	if a.Address() != "https://claude.ai/artifact/1XnzA4gQocgbaPNwYySqLK" || a.Updated.Unix() != 1797841992 || len(a.Files) != 3 {
		t.Fatalf("%s %+v", a.Address(), a)
	}
	if b, err := Read(a.Files["index.html"]); err != nil || string(b) != "<title>New</title>" {
		t.Fatalf("%q %v", b, err)
	}
	if design, board := list[1].Titles(); design != "Shop" || board != "Checkout" {
		t.Fatalf("titles %q %q", design, board)
	}
	if design, board := (Artifact{Board: "Main"}).Titles(); design != "" || board != "Main" {
		t.Fatalf("titles without a canvas %q %q", design, board)
	}
	if b := list[1]; b.Board != "Main" || b.Files["support.js"] == "" {
		t.Fatalf("%+v", b)
	}

	// A damaged entry is refused.
	data, _ := os.ReadFile(file)
	data[len(data)/2+10] ^= 0xff
	_ = os.WriteFile(file, data, 0o600)
	if _, err := Read(file); err == nil {
		t.Fatal("damage went unnoticed")
	}
}

func TestScanStops(t *testing.T) {
	var s Scanner
	if err := s.Scan(context.Background(), []string{filepath.Join(t.TempDir(), "none")}, func(Progress) {}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := WriteForTest(dir, "x", "y"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Scan(ctx, []string{dir}, func(Progress) { t.Error("reported after it was stopped") }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
