#!/bin/bash
# Opens the built app with sample pages in a throwaway library and saves pictures of each screen.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-dist/screenshots}
mkdir -p "$out"
home=$(mktemp -d ~/demo.XXXX)
trap 'rm -rf "$home"' EXIT

cp -R examples "$home/PageDock"
rm "$home/PageDock/README.md"
touch -t "$(date -v-1d +%Y%m%d1830)" "$home/PageDock"/{Business/pitch-deck,Design/brand-guide,Research/glacier,Living/tasting-menu}.html
touch -t "$(date -v-4d +%Y%m%d1110)" "$home/PageDock"/{Design/ridge-house,Research/sleep-trial,Play/match-report}.html

ui() { osascript -e "tell application \"System Events\" to $1"; }

windows="library quick-open activity activity-dark activity-comfortable dark import online server-activity server-activity-narrow settings-share settings-import settings-import-dark settings-narrow settings-hidden settings-closed" # pictures of the window alone

shot() { # name, arguments for the app
  local name=$1; shift
  open -n --env PAGEDOCK_HOME="$home" --env PAGEDOCK_DATA="$home/data" --env PAGEDOCK_NOTCH="${notch:-}" dist/PageDock.app --args -setupSeen YES -badgesSince 0 "$@"
  sleep "${wait:-7}"
  case $name in
  activity*)
    ui 'keystroke "," using command down'; sleep 2
    for i in 1 2 3 4; do
      for p in $(curl -s http://localhost:8080/business/reports/ | grep -o '/business/reports/[a-z-]*/' | sort -u); do
        curl -sL "http://localhost:8080$p" >/dev/null
      done
      sleep 1
    done
    curl -sL "http://localhost:8080${p}missing.js" >/dev/null
    sed -i '' 's/close of Dec 30/close of Dec 31/' "$home/PageDock/Business/Reports/portfolio-risk.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  focus) # with another app in front, changes keep showing at once for a few minutes
    osascript -e 'tell application "Finder" to activate'; sleep 2
    for n in first second; do echo "<!doctype html><title>Focus $n</title>$n" > "$home/PageDock/focus.html"; sleep 3; done
    has() { curl -sL "$(python3 -c "import json;print(next(p['port'] for p in json.load(open('$home/data/library.json'))['pages'] if p.get('dropPath')=='focus.html'))" | sed 's|^|http://localhost:|')/" | grep -o 'first\|second' | tail -1; }
    echo "in the background: $(has)"; open dist/PageDock.app; sleep 2; echo "in front: $(has)" ;;
  typing) # a new version arrives while a field in the page has focus
    sed -i '' 's/Version one/Version two/' "$home/PageDock/form.html"
    curl -s -X POST http://localhost:8080/_pagedock/notify
    sleep 2 ;;
  quick-open)
    ui 'keystroke "k" using command down'; sleep 1
    ui 'keystroke "re"'; sleep 1
    ui 'key code 125' ;;
  toast* | notch* | menu-bar*)
    [ "$name" = notch-opened ] && ui 'keystroke "w" using command down' && sleep 1
    if [[ $name != *error* ]]; then
      cp scripts/screenshots/transit.html "$home/PageDock/Living/Travel/$name.html"
      curl -s -X POST http://localhost:8080/_pagedock/notify >/dev/null
    fi
    sleep 1
    case $name in notch-expanded | notch-opened | notch-escape | notch-error-opened) ui 'click at {800, 54}'; sleep 1 ;; esac
    [ "$name" = notch-opened ] && ui 'click at {880, 117}' && sleep 2
    [ "$name" = notch-escape ] && ui 'key code 53' ;;
  narrow) osascript -e 'tell application "System Events" to tell process "PageDock" to set size of window 1 to {980, 600}'; sleep 1 ;;
  settings-hidden | settings-narrow) # in the smallest window, without and with the sidebar
    osascript -e 'tell application "System Events" to tell process "PageDock" to set size of window 1 to {980, 600}'; sleep 1
    ui 'keystroke "," using command down'; sleep 2 ;;
  settings-back) # Esc leaves Settings, and the list has the keyboard again: ↓ selects the next page
    ui 'keystroke "," using command down'; sleep 2; ui 'key code 53'; sleep 1; ui 'key code 125'; sleep 1 ;;
  settings-to-reading) # Esc goes back to reading
    ui 'key code 36'; sleep 2; ui 'keystroke "," using command down'; sleep 2; screencapture -x "$out/settings-over-reading.png"; ui 'key code 53'; sleep 1 ;;
  settings-closed) # with the window closed
    ui 'keystroke "w" using command down'; sleep 1; ui 'keystroke "," using command down'; sleep 3 ;;
  reading*)
    ui 'key code 36'; sleep 2
    printf '' | pbcopy; ui 'keystroke "c" using {command down, option down}'; sleep 2
    echo "copied for an agent:"; pbpaste; echo ;;
  settings-import*)
    ui 'keystroke "," using command down'; sleep 2
    # The Import row is the third, and its first button starts 273 (Comfortable: 300) before the right edge of the left column.
    if [[ $name = *comfortable* ]]; then at="456 198"; else at="485 182"; fi
    press $at; sleep 3; screencapture -x "$out/$name-1-open.png"
    ui 'key code 53'; sleep 1; screencapture -x "$out/$name-2-esc.png"; press $at; sleep 3 # Esc closes the list and stays in Settings
    if [ "$name" = settings-import ]; then # the list stays when Settings closes; then a design's boards show, and one is unticked
      ui 'keystroke "1" using command down'; sleep 1; ui 'keystroke "," using command down'; sleep 2
      press 354 312; sleep 1; press 264 336; sleep 1; screencapture -x "$out/$name-3-boards.png"
      ui 'key code 36'; sleep 6; screencapture -x "$out/$name-4-summary.png"
      press $at; sleep 1; press $at; sleep 3
    fi ;;
  settings-share) ui 'keystroke "," using command down'; sleep 2; press 1232 262; sleep 2 ;;
  server-activity*) # from the server's popover to Activity
    [ "$name" = server-activity-narrow ] && osascript -e 'tell application "System Events" to tell process "PageDock" to set size of window 1 to {980, 600}' && sleep 1
    osascript -e 'tell application "System Events" to tell process "PageDock" to set {{x, y}, {w, h}} to {position, size} of window 1' -e 'tell application "System Events" to click at {x + 100, y + h - 55}' -e 'delay 2' -e 'tell application "System Events" to click at {x + 34, y + h - 105}'
    sleep 1 ;;
  setup-import*)
    if [ "$name" = setup-import ]; then press 290 145; sleep 2; screencapture -x "$out/claude-code.png"; ui 'key code 36'; sleep 3; open dist/PageDock.app; sleep 1; fi
    if [[ $name = *comfortable* ]]; then press 215 162; else press 184 145; fi
    sleep 3
    [ "$name" = setup-import-escape ] && ui 'key code 53' && sleep 1
    # Unticks the first page, ticks the second and third, imports with Return, and closes setup with Return.
    if [ "$name" = setup-import-done ]; then press 100 204; press 100 228; press 100 252; sleep 1; screencapture -x "$out/setup-import-ticked.png"; ui 'key code 36'; sleep 6; screencapture -x "$out/setup-import-summary.png"; ui 'key code 36'; sleep 2; fi ;;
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
shot reading-comfortable -lastPlace all -lastPage "$(id sales)" -displaySize comfortable
shot server -lastPlace all -lastPage "$(id sales)"
shot activity -lastPlace activity # a place saved by an older version
shot activity-comfortable -lastPlace all -displaySize comfortable
shot server-activity -lastPlace all -lastPage "$(id sales)"
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
shot dark -lastPlace all -lastPage "$(id sales)"
shot activity-dark -lastPlace all
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to false'
echo '<!doctype html><title>Form</title><h1>Version one</h1><input autofocus value="typing here">' > "$home/PageDock/form.html"
shot form -lastPlace inbox
shot focus -lastPlace inbox
shot typing -lastPlace inbox -lastPage "$(id form)"

# Asks the internet for a file in a way that only shows when the page runs.
cat > "$home/PageDock/Play/globe.html" <<'PY'
<!doctype html><meta charset="utf-8"><title>Live globe</title><style>body{margin:0;background:#12324f;color:#fff;font:40px -apple-system;padding:60px}</style>Live globe
<script>const s = document.createElement("script"); s.src = ["https:", "", "late.example.com", "globe.js"].join("/"); document.head.append(s)</script>
PY
cp scripts/screenshots/{weather,packing}.html "$home/PageDock/Living/Travel/" # weather asks the internet for its data
shot import -lastPlace all
python3 - "$home/data/library.json" <<'PY' # the preview's web view must have reported the globe's request
import json, sys
page = next(p for p in json.load(open(sys.argv[1]))["pages"] if p["slug"] == "live-globe")
print("live globe:", page["versions"][-1].get("loads"))
PY
shot online -lastPlace online -lastPage "$(id weather)"

# Importing from the Claude app, with made-up cache files, and a stand-in for Claude Code that notes the link it gets.
python3 - "$home/Library/Application Support/Claude/Cache.noindex/Cache_Data" <<'PY'
import gzip, hashlib, json, os, struct, sys, zlib
os.makedirs(sys.argv[1])
pages = ["<title>Team dashboard</title><h1>Team dashboard</h1>", '<title>Launch progress</title><script>claude.use("db")</script>', '<title>Spring launch campaign · Photo wall</title><img src="a.png">']
files = [(i, "index.html", page) for i, page in enumerate(pages)]
for i, design, boards in (3, "Coffee shop redesign: warm and quiet or bright and bold", ["Home", "Menu", "Checkout"]), (4, "Travel journal", ["Cover", "Itinerary"]):
    files += [(i, f"project/{n}.dc.html", f"<h1>{b}</h1>") for n, b in enumerate(boards)]
    files.append((i, "project/canvas.json", json.dumps({"title": design, "boards": {f"{n}.dc.html": {"title": b} for n, b in enumerate(boards)}})))
files += [(i + 5, "index.html", f"<title>{t}</title><h1>{t}</h1>") for i, t in enumerate(["Reading list", "Budget planner", "Garden plan", "Weekly menu", "Chess clock"])]
for i, name, page in files:
    key = f"1/0/_dk_https://claude.ai https://00000000-0000-4000-8000-00000000000{i}.frame.claudeusercontent.com/_f/{1797840000 - i * 90000}-a/{name}".encode()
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
press() { # clicks at a distance from the corner of the window, or of its sheet
  osascript -e 'tell application "System Events" to tell process "PageDock"' -e 'set w to window 1' -e 'if exists sheet 1 of w then set w to sheet 1 of w' -e 'set {x, y} to position of w' -e 'end tell' -e "tell application \"System Events\" to click at {x + $1, y + $2}" || true
}
shot setup -setupSeen NO
shot setup-import -setupSeen NO
echo "link: $(cat "$home/link.txt")"
shot setup-import-escape -setupSeen NO
shot setup-import-comfortable -setupSeen NO -displaySize comfortable
shot setup-import-done -setupSeen NO
shot setup-comfortable -setupSeen NO -displaySize comfortable
shot incomplete -lastPlace all -lastPage "$(id photo || true)"
shot settings-import -lastPlace all
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
shot settings-import-dark -lastPlace all
shot settings-import-dark-comfortable -lastPlace all -displaySize comfortable
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to false'
shot settings-back -lastPlace all -lastPage "$(id sales)"
shot settings-to-reading -lastPlace all -lastPage "$(id sales)"
shot settings-closed -lastPlace all
shot settings-share -lastPlace all

# Notices, with a drawn notch because the display has none.
shot toast -lastPlace all -lastPage "$(id sales)"
shot menu-bar -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
notch=180x32
shot notch -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
shot notch-expanded -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
shot notch-opened -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
shot notch-escape -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
python3 -m http.server 8080 >/dev/null 2>&1 & busy=$! # takes the port
sleep 1; wait=3
shot notch-error -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
shot notch-error-opened -notchAlerts YES -lastPlace all -lastPage "$(id sales)"
notch= wait=1 # the toast leaves after four seconds
shot toast-error -lastPlace all -lastPage "$(id sales)"
kill $busy; wait=
for under in setup import; do # Quit must work while a sheet is open
  open -n --env PAGEDOCK_HOME="$home" --env PAGEDOCK_DATA="$home/data" dist/PageDock.app --args -setupSeen NO; sleep 6
  [ $under = import ] && press 184 145 && sleep 2
  ui 'keystroke "q" using command down'; sleep 3
  if pkill -x PageDock; then echo "quit under $under: still running"; else echo "quit under $under: ok"; fi; sleep 1
done
shot settings-hidden -sidebarHidden YES -lastPlace all
shot settings-narrow -lastPlace all
shot server-activity-narrow -lastPlace all
shot narrow -displaySize comfortable -lastPlace all -lastPage "$(id sales)" # last, because the app remembers its window size
mv "$home" "$home-full"; mkdir "$home"; trap 'rm -rf "$home" "$home-full"' EXIT
shot empty

# Pictures in the log, for agents that can't download the run's files. Each starts with SHOT and its name.
if [ -n "${PRINT_SHOTS:-}" ]; then
  for f in "$out"/*.png; do
    sips -s format jpeg -Z 1400 "$f" --out "$home.jpg" >/dev/null
    echo "SHOT $(basename "$f" .png)"; base64 -b 4000 -i "$home.jpg" | sed "s/^/B64 /"
  done
  rm -f "$home.jpg"
fi
