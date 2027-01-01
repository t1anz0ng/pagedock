#!/bin/bash
# Opens the built app with sample pages in a throwaway library and saves pictures of each screen.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-dist/screenshots}
mkdir -p "$out"
home=$(mktemp -d)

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
touch -t "$(date -v-1d +%Y%m%d1830)" "$home/PageDock/Work/roadmap.html" "$home/PageDock/学习/flashcards.html"
touch -t "$(date -v-4d +%Y%m%d1110)" "$home/PageDock/Games/snake.html"

ui() { osascript -e "tell application \"System Events\" to $1"; }

shot() { # name, arguments for the app
  local name=$1; shift
  open -n --env PAGEDOCK_HOME="$home" --env PAGEDOCK_DATA="$home/data" dist/PageDock.app --args -setupSeen YES -badgesSince 0 "$@"
  sleep 7
  case $name in
  activity)
    for i in 1 2 3; do
      for p in $(curl -s http://localhost:8080/work/reports/ | grep -o '/work/reports/[a-z-]*/' | sort -u); do
        curl -sL "http://localhost:8080$p" "http://localhost:8080${p}missing.js" >/dev/null
      done
    done
    sed -i '' 's/Sample page/Sample page, second draft/' "$home/PageDock/Work/Reports/funnel.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  typing) # a new version arrives while a field in the page has focus
    sed -i '' 's/Version one/Version two/' "$home/PageDock/form.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  quick-open)
    ui 'keystroke "k" using command down'; sleep 1
    ui 'keystroke "sample d"'; sleep 1
    ui 'key code 125' ;;
  reading) ui 'key code 36' ;;
  server) osascript -e 'tell application "System Events" to tell process "PageDock" to set {{x, y}, {w, h}} to {position, size} of window 1' -e 'tell application "System Events" to click at {x + 100, y + h - 55}' ;;
  esac
  sleep 1
  screencapture -x "$out/$name.png"
  pkill -x PageDock || true
  sleep 1
}
id() { python3 -c "import json;print(next(p['id'] for p in json.load(open('$home/data/library.json'))['pages'] if '$1' in p['slug']))"; }

shot first-run -setupSeen NO
shot library -lastPlace all -lastPage "$(id sales)"
shot comfortable -displaySize comfortable -lastPlace all -lastPage "$(id sales)"
shot info -detailTab info -groupBy category -lastPlace all -lastPage "$(id sales)"
shot inbox -lastPlace inbox -lastPage "$(id untitled)"
shot quick-open -lastPlace all -lastPage "$(id sales)"
shot reading -lastPlace all -lastPage "$(id sales)"
shot server -lastPlace all -lastPage "$(id sales)"
shot activity -lastPlace activity
echo '<!doctype html><title>Form</title><h1>Version one</h1><input autofocus value="typing here">' > "$home/PageDock/form.html"
shot form -lastPlace inbox
shot typing -lastPlace inbox -lastPage "$(id form)"
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
shot dark -lastPlace all -lastPage "$(id sales)"
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to false'
