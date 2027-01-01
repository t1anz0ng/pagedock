#!/bin/bash
# Opens the built app with sample pages in a throwaway library and saves pictures of each screen.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-dist/screenshots}
mkdir -p "$out"
home=$(mktemp -d)
export PAGEDOCK_HOME=$home PAGEDOCK_DATA=$home/data
bin=dist/PageDock.app/Contents/MacOS/PageDock

page() { # path, title, source, tags, colour
  mkdir -p "$(dirname "$home/PageDock/$1")"
  cat > "$home/PageDock/$1" <<HTML
<!doctype html><meta charset="utf-8"><title>$2</title><meta name="pagedock:source" content="$3"><meta name="pagedock:tags" content="$4">
<style>body{margin:0;font:16px -apple-system;color:#1d1d1f}header{background:$5;color:#fff;padding:48px 32px}h1{margin:0}main{padding:24px 32px;display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px}div{background:#f4f4f6;border-radius:12px;padding:18px}</style>
<header><h1>$2</h1><p>Sample page</p></header><main><div>Sample A</div><div>Sample B</div><div>Sample C</div><div>Sample D</div></main>
HTML
}
page "Work/Reports/sales.html" "Quarterly sales dashboard" claude "sales, dashboard" "#3b6fe0"
page "Work/Reports/funnel.html" "Signup funnel" chatgpt "growth" "#1f8f70"
page "Work/roadmap.html" "Roadmap 2027" gemini "planning" "#7a4fe0"
page "学习/物理/wave.html" "波的干涉演示" claude "物理, 演示" "#d0704f"
page "学习/flashcards.html" "Flashcards" kimi "" "#2f3a52"
page "Games/snake.html" "Snake" cursor "game" "#4b4b50"
page "note.html" "Untitled experiment" "" "" "#888888"

shot() { # name, arguments for the app
  local name=$1; shift
  "$bin" -setupSeen YES "$@" &
  local pid=$!
  sleep 7
  if [ "$name" = activity ]; then
    for i in $(seq 12); do for p in $(curl -s http://localhost:8080/work/reports/ | grep -o '/work/reports/[a-z]*/'); do curl -sL "http://localhost:8080$p" >/dev/null; done; curl -sL http://localhost:8080/work/reports/sales/missing.js >/dev/null; done
    sleep 2
  fi
  screencapture -x "$out/$name.png"
  kill $pid; wait $pid 2>/dev/null || true
  sleep 1
}
shot first-run -setupSeen NO
id=$(python3 -c "import json;print(next(p['id'] for p in json.load(open('$home/data/library.json'))['pages'] if 'sales' in p['slug']))")
shot all -lastPlace all -lastPage "$id"
shot list -lastPlace all -lastPage none
shot activity -lastPlace activity
shot dark -lastPlace all -lastPage "$id" -AppleInterfaceStyle Dark
cat "$home/.pagedock/config.json"
