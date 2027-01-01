#!/bin/bash
# Opens the built app with sample pages in a throwaway library and saves pictures of each screen.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-dist/screenshots}
mkdir -p "$out"
home=$(mktemp -d ~/demo.XXXX)
trap 'rm -rf "$home"' EXIT

page() { # path, title, subtitle, source, tags, dark colour, light colour, kind of picture
  mkdir -p "$(dirname "$home/PageDock/$1")"
  python3 - "$@" > "$home/PageDock/$1" <<'PY'
import math, sys
_, title, sub, source, tags, dark, light, kind = sys.argv[1:]
bars = "".join(f'<rect x="{i*40+250}" y="{300-h}" width="28" height="{h}" rx="6" fill="{light if i%3 else "#fff"}"/>'
               for i, h in enumerate(60 + 90 * (1 + math.sin(i * .9)) + i * 5 for i in range(8)))
waves = "".join(f'<circle cx="{x}" cy="150" r="{r}" fill="none" stroke="{light}" stroke-width="3" opacity="{1-r/260:.2f}"/>' for x in (200, 400) for r in range(20, 260, 24))
art = {
  "chart": bars,
  "hills": f'<ellipse cx="455" cy="95" rx="44" ry="56" fill="#ffe2a8"/><path d="M0 230Q130 90 270 210T600 150V320H0Z" fill="{light}"/><path d="M0 270Q180 170 340 260T600 230V320H0Z" fill="#fff" opacity=".55"/>',
  "waves": waves,
  "cards": "".join(f'<rect x="{230+i*50}" y="{50+i*22}" width="230" height="160" rx="18" fill="{c}" transform="rotate({i*7-9} {345+i*50} 130)"/>' for i, c in enumerate([light, "#ffffff", "#ffd27d"])),
  "grid": "".join(f'<rect x="{x*44+280}" y="{y*44+30}" width="36" height="36" rx="8" fill="{light if (x*y+x)%3 else "#fff"}"/>' for x in range(7) for y in range(6)),
}[kind]
rows = "".join(f'<div><b>{n}</b><span>{t}</span></div>' for n, t in [("01", "Overview"), ("02", "What changed"), ("03", "Next steps"), ("04", "Notes")])
print(f"""<!doctype html><meta charset="utf-8"><title>{title}</title><meta name="pagedock:source" content="{source}"><meta name="pagedock:tags" content="{tags}">
<style>body{{margin:0;font:16px -apple-system;color:#23262d}}header{{position:relative;height:330px;background:{dark};color:#fff;overflow:hidden}}
header svg{{position:absolute;right:0;bottom:0;height:100%;max-width:100%}}.t{{position:absolute;left:40px;top:36px;z-index:1;text-shadow:0 1px 14px {dark}}}
h1{{font-size:42px;letter-spacing:-1px;margin:0 0 8px;max-width:9em;line-height:1.1}}p{{margin:0;font-size:18px;opacity:.9}}
main{{padding:28px 40px;display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:14px}}main div{{border:1px solid #e6e8ee;border-radius:14px;padding:18px;display:flex;gap:12px}}b{{color:{dark}}}</style>
<header><div class="t"><h1>{title}</h1><p>{sub}</p></div><svg viewBox="0 0 600 320" {"preserveAspectRatio=none style=width:100%" if kind == "hills" else ""}>{art}</svg></header><main>{rows}</main>""")
PY
}
page "Work/Reports/sales.html" "Quarterly sales" "Sample data, October to December" claude "sales, dashboard" "#1f4fc4" "#7fb0ff" chart
page "Work/Reports/funnel.html" "Signup funnel" "Sample data by week" chatgpt "growth" "#10644c" "#62cfa6" chart
page "Work/roadmap.html" "Roadmap 2027" "Themes for the year" gemini "planning" "#5a35b8" "#b79bff" cards
page "学习/物理/wave.html" "波的干涉演示" "两个波源" claude "物理, 演示" "#a84a2b" "#ffb896" waves
page "学习/flashcards.html" "Flashcards" "Forty words a day" kimi "" "#25344f" "#8fa9d6" cards
page "Travel/trip.html" "Autumn on foot" "Four days in the hills" claude "trip" "#b4532a" "#3f6b57" hills
page "Games/tiles.html" "Tile puzzle" "Clear the board" cursor "game" "#23252b" "#f0913a" grid
page "note.html" "Untitled experiment" "First draft" "" "" "#5f6773" "#b9c2cf" grid
touch -t "$(date -v-1d +%Y%m%d1830)" "$home/PageDock/Work/roadmap.html" "$home/PageDock/学习/flashcards.html"
touch -t "$(date -v-4d +%Y%m%d1110)" "$home/PageDock/Games/tiles.html"

ui() { osascript -e "tell application \"System Events\" to $1"; }

windows="library quick-open activity dark import online" # pictures of the window alone

shot() { # name, arguments for the app
  local name=$1; shift
  open -n --env PAGEDOCK_HOME="$home" --env PAGEDOCK_DATA="$home/data" dist/PageDock.app --args -setupSeen YES -badgesSince 0 "$@"
  sleep 7
  case $name in
  activity)
    for i in 1 2 3 4; do
      for p in $(curl -s http://localhost:8080/work/reports/ | grep -o '/work/reports/[a-z-]*/' | sort -u); do
        curl -sL "http://localhost:8080$p" >/dev/null
      done
      sleep 1
    done
    curl -sL "http://localhost:8080${p}missing.js" >/dev/null
    sed -i '' 's/Sample data by week/Sample data by month/' "$home/PageDock/Work/Reports/funnel.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  typing) # a new version arrives while a field in the page has focus
    sed -i '' 's/Version one/Version two/' "$home/PageDock/form.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  quick-open)
    ui 'keystroke "k" using command down'; sleep 1
    ui 'keystroke "re"'; sleep 1
    ui 'key code 125' ;;
  reading) ui 'key code 36' ;;
  claude-app*)
    if [ "$name" = claude-app ]; then press "Import with Claude Code"; sleep 3; osascript -e 'tell application "PageDock" to activate'; fi
    press "Choose…"; sleep 2
    if [ "$name" = claude-app-done ]; then press "Import 1"; sleep 4; press "Done"; sleep 2; fi ;;
  server) osascript -e 'tell application "System Events" to tell process "PageDock" to set {{x, y}, {w, h}} to {position, size} of window 1' -e 'tell application "System Events" to click at {x + 100, y + h - 55}' ;;
  esac
  sleep 1
  if [[ " $windows " == *" $name "* ]]; then
    screencapture -x -l "$(swift scripts/window-id.swift)" "$out/$name.png"
  else
    screencapture -x "$out/$name.png"
  fi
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
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
shot dark -lastPlace all -lastPage "$(id sales)"
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to false'
echo '<!doctype html><title>Form</title><h1>Version one</h1><input autofocus value="typing here">' > "$home/PageDock/form.html"
shot form -lastPlace inbox
shot typing -lastPlace inbox -lastPage "$(id form)"

# Asks the internet for a file in a way that only shows when the page runs.
cat > "$home/PageDock/Games/globe.html" <<'PY'
<!doctype html><meta charset="utf-8"><title>Live globe</title><style>body{margin:0;background:#12324f;color:#fff;font:40px -apple-system;padding:60px}</style>Live globe
<script>const s = document.createElement("script"); s.src = ["https:", "", "late.example.com", "globe.js"].join("/"); document.head.append(s)</script>
PY
page "Travel/weather.html" "Trip weather" "Forecast for the week" claude "trip" "#1d6a8a" "#8fd3ea" waves
echo '<script>const API = "https://api.example.com/v1"; fetch(`${API}/forecast`).catch(() => {})</script>' >> "$home/PageDock/Travel/weather.html"
page "Travel/packing.html" "Packing list" "Four days, one bag" claude "trip" "#3f6b57" "#f0c987" cards
shot import -lastPlace all
python3 - "$home/data/library.json" <<'PY' # the preview's web view must have reported the globe's request
import json, sys
page = next(p for p in json.load(open(sys.argv[1]))["pages"] if p["slug"] == "live-globe")
print("live globe:", page["versions"][-1].get("loads"))
PY
shot online -lastPlace online -lastPage "$(id weather)"

# Importing from the Claude app, with made-up cache files, and a stand-in for Claude Code that notes the link it gets.
python3 - "$home/Library/Application Support/Claude/Cache.noindex/Cache_Data" <<'PY'
import gzip, hashlib, os, struct, sys, zlib
os.makedirs(sys.argv[1])
pages = ["<title>Team dashboard</title><h1>Team dashboard</h1>", '<title>Launch progress</title><script>claude.use("db")</script>', '<title>Photo wall</title><img src="a.png">']
for i, page in enumerate(pages):
    key = f"1/0/_dk_https://claude.ai https://00000000-0000-4000-8000-00000000000{i}.frame.claudeusercontent.com/_f/{1797840000 - i * 90000}-a/index.html".encode()
    body, head = gzip.compress(page.encode()), b"HTTP/1.1 200\0content-encoding:gzip\0"
    end = lambda flags, data, size: struct.pack("<QIIII", 0xf4fa6f45970d41d8, flags, zlib.crc32(data), size, 0)
    name = struct.unpack("<Q", hashlib.sha1(key).digest()[:8])[0]
    with open(f"{sys.argv[1]}/{name:016x}_0", "wb") as f:
        f.write(struct.pack("<QIIII", 0xfcfb6d1ba7725c30, 5, len(key), 0, 0) + key + body + end(1, body, 0) + head + hashlib.sha256(key).digest() + end(3, head, len(head)))
PY
osacompile -o "$home/Agent.app" -e "on open location u" -e "do shell script \"echo \" & quoted form of u & \" > $home/link.txt\"" -e "end open location"
plutil -replace CFBundleIdentifier -string com.example.agent "$home/Agent.app/Contents/Info.plist"
plutil -insert CFBundleURLTypes -json '[{"CFBundleURLName":"agent","CFBundleURLSchemes":["claude-cli"]}]' "$home/Agent.app/Contents/Info.plist"
codesign -f -s - "$home/Agent.app"
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$home/Agent.app"
press() { # clicks the button with this title, wherever it is in the window
  osascript -e 'tell application "System Events" to tell process "PageDock"' -e 'repeat with e in entire contents of window 1' \
    -e "try" -e "if role of e is \"AXButton\" and (name of e is \"$1\" or description of e is \"$1\") then" -e 'click e' -e 'return "pressed"' -e 'end if' -e 'end try' -e 'end repeat' -e 'end tell' || true
}
shot setup -setupSeen NO
shot claude-app -setupSeen NO
echo "link: $(cat "$home/link.txt")"
shot claude-app-done -setupSeen NO
for n in import online setup claude-app claude-app-done; do sips -s format jpeg -Z 1400 "$out/$n.png" --out "/tmp/$n.jpg" >/dev/null; echo "SHOT $n"; base64 -b 4000 -i "/tmp/$n.jpg" | sed "s/^/B64 /"; done # temporary
