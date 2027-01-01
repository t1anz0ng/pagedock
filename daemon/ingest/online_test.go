package ingest

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNeeds(t *testing.T) {
	for page, want := range map[string]string{
		`<script>fetch("https://api.test.com/v1")</script>`:                                                       "[{data [api.test.com]}]",
		"<script>const API = 'https://api.test.com/v1'; fetch(`${API}/x`); axios.get(API)</script>":               "[{data [api.test.com]}]",
		`<script>new WebSocket("wss://live.test.com/a"); x.open("GET", "https://b.test.com/")</script>`:           "[{data [b.test.com live.test.com]}]",
		`<iframe src="https://www.youtube.com/embed/x"></iframe>`:                                                 "[{embed [www.youtube.com]}]",
		`<script>const db = await claude.use("db"), u = await claude.use("user")</script>`:                        "[{claude-data []}]",
		`<script>const a = await window.claude.use("mcp")</script>`:                                               "[{claude []}]",
		`<script>const a = await window.claude.complete("hi")</script>`:                                           "[{claude []}]",
		`<p>fetch("https://api.test.com")</p><a href="https://example.com">x</a>`:                                 "[]",
		`<script>fetch("data.json"); fetch("http://localhost:3000/"); const DOCS = "https://x.test.com"</script>`: "[]",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(Needs(dir)); got != want {
			t.Errorf("%s\n got %s\nwant %s", page, got, want)
		}
	}
}

func TestMakeOfflineInMorePlaces(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "index.html")
	page := `<div style="background:url('https://cdn.test.com/bg.png')"></div>
<img srcset="https://cdn.test.com/a.png 1x, https://cdn.test.com/b.png 2x">
<svg><image href="https://cdn.test.com/c.png"/></svg>
<script type="text/babel" data-type="module">import React from "https://esm.sh/react"; const a = <b>hi</b></script>`
	if err := os.WriteFile(file, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	left, err := makeOffline(context.Background(), dir, &http.Client{Transport: cdn{
		"https://cdn.test.com/bg.png": "1", "https://cdn.test.com/a.png": "2", "https://cdn.test.com/b.png": "3",
		"https://cdn.test.com/c.png": "4", "https://esm.sh/react": "export default 1",
	}})
	out, _ := os.ReadFile(file)
	if err != nil || len(left) != 0 || strings.Contains(string(out), "https://") || strings.Count(string(out), OfflineDir+"/") != 5 || !strings.Contains(string(out), " 2x") {
		t.Fatalf("%v %v\n%s", err, left, out)
	}
}
