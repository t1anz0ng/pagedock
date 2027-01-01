package manager

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestReactCodeCanBeEdited(t *testing.T) {
	m, home := open(t)
	vault := filepath.Join(home, "PageDock")
	p := publish(t, m, Publish{HTML: "export default function TeaTimer() {\n  return <p>Oolong</p>;\n}"})
	if p.Name != "Tea Timer" || len(p.Online) != 0 {
		t.Fatalf("%+v", p)
	}
	want(t, p.URL, 200, "Oolong")
	scan := func() map[string]string {
		_, problems, _ := m.Scan(context.Background(), "agent", 0)
		return problems
	}
	scan()
	note, err := m.AgentNote(p.ID)
	source := filepath.Join(vault, m.Page(p.ID).DropPath, "source.tsx")
	if err != nil || !strings.Contains(note, "File: "+source+"\n") {
		t.Fatalf("%v %s", err, note)
	}
	write(t, source, "export default () => <p>Assam tea</p>;")
	if problems := scan(); len(problems) != 0 {
		t.Fatal(problems)
	}
	want(t, p.URL, 200, "Assam tea")
	if note, _ := m.AgentNote(p.ID); !strings.Contains(note, "File: "+source+"\n") || strings.Contains(note, "differs") {
		t.Fatal(note)
	}
	now := m.Page(p.ID).Current
	scan()
	if m.Page(p.ID).Current != now || len(m.State().Pages) != 1 {
		t.Fatal("reading it again changed something")
	}
	// Code with a mistake leaves the page as it was.
	write(t, source, "export default () => <p>Green tea<p>;")
	if problems := scan(); len(problems) != 1 {
		t.Fatal(problems)
	}
	want(t, p.URL, 200, "Assam tea")
}

func TestSourceInTheVaultIsNoPage(t *testing.T) {
	m, home := open(t)
	vault := filepath.Join(home, "PageDock")
	before := len(m.State().Pages)
	app := filepath.Join(vault, "Work", "app")
	write(t, filepath.Join(app, "package.json"), `{"devDependencies":{"vite":"^7"}}`)
	write(t, filepath.Join(app, "index.html"), `<div id="root"></div><script type="module" src="/src/main.tsx"></script>`)
	file := write(t, filepath.Join(vault, "Work", "Tea.jsx"), "export default () => <p>tea</p>")
	got := m.notify(file).(map[string]any)
	problems := got["problems"].(map[string]string)
	if got["ok"] != false || !strings.Contains(problems["Work/app"], "Build it first") || !strings.Contains(problems["Work/Tea.jsx"], "React code") || len(m.State().Pages) != before {
		t.Fatalf("%+v", got)
	}
	if _, err := m.Publish(context.Background(), Publish{Path: app, Link: true}); err == nil {
		t.Fatal("a project that isn't built was linked")
	}
	write(t, filepath.Join(app, "dist", "index.html"), "<title>Tea shop</title>")
	if _, problems, _ := m.Scan(context.Background(), "file", 0); len(problems) != 0 || len(m.State().Pages) != before+1 {
		t.Fatal(problems)
	}
}
