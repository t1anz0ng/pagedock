package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBakeData(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		file := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("index.html", `<!doctype html><html><head><title>P</title><script>claude.use("db")</script></head></html>`)
	put("claude-data/items.jsonl", `{"notice":"x","id":"a","data":{"n":1}}`+"\n\n"+`{"id":"b","data":{"n":2}}`+"\n")
	put("claude-data/boards/b1/columns.jsonl", `{"id":"c","data":{}}`)
	for range 2 { // baking again changes nothing
		if err := BakeData(dir, "index.html"); err != nil {
			t.Fatal(err)
		}
	}
	page, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if strings.Count(string(page), "claude-data.js") != 1 || !strings.Contains(string(page), `<head><script src="_offline/claude-data.js">`) {
		t.Fatalf("%s", page)
	}
	code, _ := os.ReadFile(filepath.Join(dir, claudeDataFile))
	for _, want := range []string{`"items/a":{"n":1}`, `"items/b":{"n":2}`, `"boards/b1/columns/c":{}`} {
		if !strings.Contains(string(code), want) {
			t.Errorf("no %s", want)
		}
	}
	if n := Needs(dir); len(n) != 0 {
		t.Errorf("still needs %v", n)
	}
	put("claude-data/items.jsonl", "not json")
	if BakeData(dir, "index.html") == nil {
		t.Error("damaged data was accepted")
	}
}
