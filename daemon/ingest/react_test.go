package ingest

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const counter = `import React, { useState } from "react";

export default function CupCounter() {
  const [n, setN] = useState(0);
  return <button className="px-4 py-2 rounded bg-black bg-opacity-50" onClick={() => setN(n + 1)}>Cups: {n} {"</script><!--"}</button>;
}`

func TestReactCode(t *testing.T) {
	for text, want := range map[string]bool{
		counter:                        true,
		"```jsx\n" + counter + "\n```": true,
		"const { useState } = React;\nfunction App() { return <b>hi</b> }":                                true,
		"// Tea\nconst Tea = () => <p className=\"x\">hi</p>;":                                            true,
		"<!doctype html><script type=module>\nimport React from \"react\"\n</script>":                     false,
		"Here it is:\n<html><script type=\"text/babel\">\nfunction App() { return <b>hi</b> }\n</script>": false,
		"<div className=\"a\">hi</div>":                                                                   false,
		"Use <b>React</b> to import things from \"react\".":                                               false,
		"function Area() { return a < b }":                                                                false,
		"import x from \"./x.js\";\ndocument.body.append(x);":                                             false,
	} {
		if got := reactCode(text) != ""; got != want {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

func TestReactBecomesAPage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "page")
	info, err := CopyHTML(t.Context(), "```jsx\n"+counter+"\n```", dir) // needs no internet
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	page := string(data)
	if info.Title != "Cup Counter" || info.Entry != "index.html" || info.Files != 2 || len(info.Externals) != 0 || len(Missing(dir, "index.html")) != 0 || len(Needs(dir)) != 0 {
		t.Fatalf("%+v %v %v", info, Missing(dir, "index.html"), Needs(dir))
	}
	if strings.Count(page, "</script>") != 2 || strings.Count(page, "<!--") != 1 || !strings.Contains(page, "bg-black/50") || !strings.Contains(page, "tailwindcss") || !strings.Contains(page, "@license React") {
		t.Fatalf("%.3000s", page)
	}
	if src, _ := os.ReadFile(filepath.Join(dir, ReactSource(dir))); string(src) != counter {
		t.Fatalf("%q", src)
	}
	if text := Text(filepath.Join(dir, "index.html")); !strings.Contains(text, "Cups:") || len(text) > len(counter) {
		t.Fatalf("%.300q", text)
	}

	// Copied as it is, until the code is edited.
	again := filepath.Join(t.TempDir(), "a")
	if _, err := CopyPath(t.Context(), dir, again); err != nil {
		t.Fatal(err)
	}
	if same, _ := os.ReadFile(filepath.Join(again, "index.html")); string(same) != page {
		t.Fatal("the page was made again")
	}
	if index := filepath.Join(again, "index.html"); !Sealed(index) {
		t.Fatal("no seal")
	} else if _ = os.WriteFile(index, []byte(page+" "), 0o644); Sealed(index) {
		t.Fatal("the seal doesn't notice an edit")
	}
	_ = os.WriteFile(filepath.Join(dir, "source.tsx"), []byte(strings.ReplaceAll(counter, "Cups", "Mugs")), 0o644)
	edited := filepath.Join(t.TempDir(), "b")
	if _, err := CopyPath(t.Context(), dir, edited); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(filepath.Join(edited, "index.html")); !strings.Contains(string(now), "Mugs") || strings.Contains(string(now), "Cups") {
		t.Fatal("the edit isn't in the page")
	}
}

func TestReactWithLibraries(t *testing.T) {
	const ask = "?external=react,react-dom,three,chart.js,leaflet&deps=react-is@19&target=es2022"
	client := &http.Client{Transport: cdn{
		"https://esm.sh/tea-time" + ask:                 `export * from "/tea-time@2.0.0/es2022/tea.mjs"`,
		"https://esm.sh/tea-time@2.0.0/es2022/tea.mjs":  `import { useState } from "react"; import "./more.mjs"; export const Tea = () => useState("oolong")[0]; export const unused = "left out"`,
		"https://esm.sh/tea-time@2.0.0/es2022/more.mjs": `globalThis.more = "assam"`,
		"https://esm.sh/tea-time/tea.css" + ask:         `p { color: teal; background: url(images/a.png) }`,
		"https://esm.sh/tea-time/images/a.png":          "\x89PNG\r\n\x1a\n",
		shadcn + "ui/card.tsx":                          `import { cn } from "@/lib/utils"; export function Card({ x }: { x: string }) { return <i className={cn("card", x)} /> }`,
		"https://esm.sh/clsx" + ask:                     `export const clsx = (a) => a.join(" ")`,
		"https://esm.sh/tailwind-merge@3" + ask:         `export const twMerge = (a) => a`,
	}}
	make := func(code string) (string, error) {
		page, err := convert(context.Background(), client, code, "source.tsx")
		return string(page), err
	}
	page, err := make(`import { Tea } from "tea-time"; import "tea-time/tea.css"; import { Card } from "@/components/ui/card"; import type { Kind } from "./kinds";
const App = () => <p><Tea /><Card x="y" /></p>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"oolong", "assam", "color:teal", "data:image/png;base64,", "--primary:"} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q", want)
		}
	}
	if strings.Contains(page, "esm.sh") || strings.Contains(page, "left out") {
		t.Error("the page has too much in it")
	}
	for code, want := range map[string]string{
		`import x from "./data"; export default () => <p>{x}</p>`:                        "./data",
		`import { api } from "@/lib/api"; export default () => <p>{api}</p>`:             "@/lib/api",
		`import Link from "next/link"; export default () => <Link href="/" />`:           "Next.js",
		`import { Stack } from "cursor/canvas"; export default () => <Stack />`:          "Cursor canvas",
		`import x from "not-there"; export default () => <p>{x}</p>`:                     "not-there",
		`import { Milk } from "tea-time"; export default () => <Milk />`:                 "“Milk”, which tea-time",
		`import x from "http://192.168.0.1/a.js"; export default () => <p>{x}</p>`:       "can't download",
		"import React from \"react\";\nexport default function A() {\n  return <div><p>": "too early",
		"export default function A() {\n  const a = = 1;\n  return <p>{a}</p>\n}\n":      "line 2",
		`const size = 3;`: "no React component",
	} {
		if _, err := make(code); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s\n got %v\nwant %s", code, err, want)
		}
	}
}

func TestReactThatShowsItself(t *testing.T) {
	page, err := convert(t.Context(), &http.Client{Transport: cdn{}}, `const { useState } = React;
function App() { const [a] = useState(1); return <b>{a}</b> }
ReactDOM.render(<App />, document.getElementById("app"));`, "source.jsx")
	if err != nil || !strings.Contains(string(page), `<div id="app">`) || strings.Contains(string(page), "tailwindcss") {
		t.Fatalf("%v %.400s", err, page)
	}
}

func TestPlainOpacity(t *testing.T) {
	for in, want := range map[string]string{
		`"fixed bg-black bg-opacity-50 flex"`:               `"fixed bg-black/50 flex"`,
		`'hover:bg-opacity-20 hover:bg-white bg-red-500'`:   `' hover:bg-white/20 bg-red-500'`,
		"`text-gray-900 text-opacity-75 border-opacity-10`": "`text-gray-900/75 `",
		`"group-hover:opacity-50 bg-black"`:                 `"group-hover:opacity-50 bg-black"`,
	} {
		if got := plainOpacity(in); strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
			t.Errorf("%s: got %s", in, got)
		}
	}
}

func TestProjectsThatArentBuilt(t *testing.T) {
	vite := `<!doctype html><title>App</title><div id="root"></div><script type="module" src="/src/main.tsx"></script>`
	for name, c := range map[string]struct {
		files map[string]string
		want  string // "" when it is a page
	}{
		"vite":             {map[string]string{"package.json": `{"devDependencies":{"vite":"^7"}}`, "index.html": vite, "src/main.tsx": "x"}, "Build it first"},
		"built":            {map[string]string{"package.json": `{"devDependencies":{"vite":"^7"}}`, "index.html": vite, "dist/index.html": "<p>ready"}, ""},
		"in a folder":      {map[string]string{"app/package.json": `{}`, "app/index.html": vite}, "Build it first"},
		"javascript":       {map[string]string{"package.json": `{}`, "index.html": `<script type="module" src="/main.js"></script>`, "main.js": "import { a } from './a.js'", "a.js": "import * as THREE from 'three'"}, "Build it first"},
		"next":             {map[string]string{"package.json": `{"dependencies":{"next":"16"}}`, "app/page.tsx": "x", "public/logo.svg": "<svg/>", "logo.svg": "<svg/>"}, "Next.js"},
		"exported":         {map[string]string{"package.json": `{"dependencies":{"next":"16"}}`, "app/page.tsx": "x", "out/index.html": "<p>ready"}, ""},
		"create-react-app": {map[string]string{"package.json": `{"dependencies":{"react-scripts":"5"}}`, "public/index.html": `<div id="root"></div>`, "src/index.js": "x"}, "Build it first"},
		"components":       {map[string]string{"a/Tea.tsx": "x", "b/Cup.tsx": "x"}, "React code"},
		"plain":            {map[string]string{"package.json": `{"scripts":{"start":"serve"}}`, "index.html": `<script type="module" src="main.js"></script>`, "main.js": "import { a } from './a.js'", "a.js": "export const a = 1"}, ""},
		"mapped":           {map[string]string{"package.json": `{}`, "index.html": `<script type="importmap">{}</script><script type="module" src="main.js"></script>`, "main.js": "import 'three'"}, ""},
		"babel":            {map[string]string{"index.html": `<div id="root"></div><script type="text/babel" src="app.jsx"></script>`, "app.jsx": "x"}, ""},
		"about projects":   {map[string]string{"index.html": `<p>Write %PUBLIC_URL% or &lt;script type="module" src="/src/main.tsx"></p>`}, ""},
		"no project":       {map[string]string{"index.html": `<script type="module" src="main.js"></script>`, "main.js": "import 'three'"}, ""},
	} {
		dir := filepath.Join(t.TempDir(), "p")
		for f, text := range c.files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
			_ = os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644)
		}
		_, err := CopyPath(t.Context(), dir, filepath.Join(t.TempDir(), "out"))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := CopyHTML(t.Context(), vite, t.TempDir()); err == nil {
		t.Error("the template of a project was added")
	}
}
