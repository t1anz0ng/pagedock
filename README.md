# PageDock

A Mac app that keeps the HTML pages your AI tools make, such as Claude artifacts, ChatGPT canvases,
reports and prototypes, and hosts them on your own computer. File them by category and folder, track
versions and where they came from, search inside them, and open them without internet.

The app is SwiftUI. Behind it runs a small Go control plane with [Caddy](https://caddyserver.com)
built in, so pages are served by the same file server as `caddy file-server`.

![The page library: categories on the left, pages by date in the middle, a live preview on the right](docs/images/library.png)

| Quick open with ⌘K | What agents, files and requests are doing | Dark mode |
|---|---|---|
| ![Quick open](docs/images/quick-open.png) | ![Activity](docs/images/activity.png) | ![The library in dark mode](docs/images/dark.png) |

*PageDock with sample pages.*

## Install

Download `PageDock.dmg` from the [releases page](https://github.com/t1anz0ng/pagedock/releases), open it and
drag PageDock to Applications. It needs macOS 14 or later, on Apple silicon or Intel. The app isn't notarized,
so macOS blocks it the first time: choose **Open Anyway** in System Settings > Privacy & Security.

## Build

You need macOS 14 or later, Go (see `daemon/go.mod` for the version) and Xcode or its Command Line Tools.

```sh
scripts/build-app.sh
open dist/PageDock.app
```

`scripts/build-app.sh --package` makes `dist/PageDock.dmg` for Apple silicon and Intel.
To publish a release, set a new version in `scripts/Info.plist` and run the **Release** workflow.
It builds the DMG for a look first. Then run **Publish** to release that same file.

## Put pages in

- Drop HTML files, folders or zips on the window, or paste HTML with ⇧⌘V.
- Let an agent do it. Install the skill from **Settings > AI Tools**. It tells the agent to write into
  the drop folder (`~/PageDock` at first) and then send one request:

```sh
mkdir -p ~/PageDock/Work/Reports
cp report.html ~/PageDock/Work/Reports/
curl -X POST http://localhost:8080/_pagedock/notify    # answers with the page's link
```

The request is optional, because PageDock also watches the folder. While PageDock is the active app,
changes show at once, also in linked folders. In the background that goes on until nothing has changed
for 5 minutes. After that it updates at most every 15 seconds until you come back, to save power.
A request always shows the page at once. `~/.pagedock/config.json` always
holds the current folder and address. The full instructions for agents are in
[`SKILL.md`](daemon/manager/SKILL.md).

To have an agent change a page, choose **Copy for Agent** (⌥⌘C) and paste the result into its chat. It holds
the page's title, link and the file to edit. A page that has no file in the drop folder gets one there.

To bring in pages you already have, use **Bring in existing pages** in the same place. An agent can find pages on your Mac and artifacts in your Claude account, or you can choose from the artifacts you have opened in the Claude desktop app.
You see a list first, and only what you approve is copied. The originals stay where they are.

## Good to know

- New pages get a copy of the scripts, styles, fonts and images they load from the web. Calls that a
  page makes to web APIs still need internet.
- Each page has a port of its own, so a script in one page can't read another page or its saved data.
  Addresses such as `localhost:8080/work/reports/sales/` forward to it.
- PageDock keeps the latest 20 versions of a page. You can change that in Settings.
- Only this Mac can open your pages until you turn on **Share on local network**.
- Files and folders whose names start with a dot are never served.
- The interface is compact at first. Choose Comfortable in Settings or the View menu for larger text and rows.
- A short notice appears when a page arrives or the server fails. Settings can show it below the camera notch instead.
- Deleted pages go to the Trash.

## Code

| Path | What it does |
| --- | --- |
| `app/` | The SwiftUI app. Colours and panel style are in `Theme.swift`. |
| `daemon/library` | Data model and organising rules |
| `daemon/claudecache` | Finds artifacts in the Claude desktop app's cache, when asked to |
| `daemon/ingest` | Reads files, folders and zips, saves web files for offline use, and finds what still needs the internet |
| `daemon/host` | Caddy configuration and the request log |
| `daemon/manager` | Library on disk, versions, search, drop folder, skill |
| `daemon/api` | Local API for the app, protected by a token that changes at each launch |

Run the tests with `cd daemon && go test ./...`.
