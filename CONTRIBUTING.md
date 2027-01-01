# Contributing to PageDock

The app is SwiftUI. Behind it runs a small Go control plane with [Caddy](https://caddyserver.com) built in, which serves the pages.

## Build

You need macOS 14 or later, Go (see `daemon/go.mod` for the version) and Xcode or its Command Line Tools.

```sh
scripts/build-app.sh
open dist/PageDock.app
```

`scripts/build-app.sh --package` makes `dist/PageDock.dmg` for Apple silicon and Intel. It needs Xcode.

## Test

```sh
cd daemon
go test ./manager -run DropFolder   # while you work: only what your change affects
go vet ./... && go test ./...       # once before a Go change goes onto main
```

Go reuses the results of packages that didn't change.

CI also builds the app and takes pictures of each screen with `scripts/screenshots.sh`. Changes don't wait for it: [AGENTS.md](AGENTS.md) says how they get onto `main`.
The pictures in the README show the pages in [`examples/`](examples).

## Code

| Path | What it does |
| --- | --- |
| `app/` | The SwiftUI app. Colours and panel style are in `Theme.swift`. |
| `daemon/library` | Data model and organising rules |
| `daemon/claudecache` | Finds artifacts in the Claude desktop app's cache, when asked to |
| `daemon/ingest` | Reads files, folders and zips, turns React code into pages, saves web files for offline use, and finds what still needs the internet. `web/` holds the unchanged files of React and Tailwind that go into those pages. |
| `daemon/host` | Caddy configuration and the request log |
| `daemon/manager` | Library on disk, versions, search, Vault, skill |
| `examples/` | Made-up pages that the pictures show. `scripts/screenshots.sh` uses them as its library, and adds the ones in `scripts/screenshots/` on the way. |
| `daemon/api` | Local API for the app, protected by a token that changes at each launch |

[docs/architecture.md](docs/architecture.md) explains how these fit together, and why they work the way they do.

## How pages get in and out

- PageDock watches the Vault, the folder that agents write pages into. An agent can also send a request after it writes a page, and gets the page's link back:

  ```sh
  mkdir -p ~/PageDock/Work/Reports
  cp report.html ~/PageDock/Work/Reports/
  curl -X POST http://localhost:8080/_pagedock/notify
  ```

- Changes show at once while PageDock is the active app, and in the background until nothing has changed for 5 minutes. After that it updates at most every 15 seconds until you come back, to save power. A request always shows the page at once.
- `~/.pagedock/config.json` always holds the current Vault folder (`dropDir`) and address. The full instructions for agents are in [`SKILL.md`](daemon/manager/SKILL.md).
- All pages share one port. Each has a name of its own, `<id>.localhost:8080`, so a script in one page can't read another page or its saved data. Cookies are the exception: in Safari a page can set a cookie for every `localhost` address, so don't rely on cookies being private to a page. PageDock signs its own. Addresses such as `localhost:8080/work/reports/sales/` and `localhost:8080/p/<id>` forward to it.
- Pages also get a port of their own, from 42000 up, where names don't work: on macOS 14 and 15, where Safari can't open them, and for other devices while you share on the local network.
- Pages from before 0.0.7 keep answering on their old port, which forwards to the name. On a browser's first visit, PageDock copies what the page saved at its old address. `daemon/host/collect.go` explains how. Data that can't be copied keeps the page at its old port in that browser.
- If another app holds the port at start, PageDock uses the next free one until hosting starts again. A PageDock server that outlived its app is stopped first. If the app is already open with the same library, that copy comes to the front.
- PageDock updates an installed skill only if it is the unchanged text of some release, and keeps a copy that the person edited. `shippedSkills` in `daemon/manager/skill.go` lists those texts. When you change `SKILL.md`, a test tells you what to add there.
- Files and folders whose names start with a dot are never served.

## Release

Releases are built and published on a Mac with Xcode, and `gh` signed in:

1. Set both versions in `scripts/Info.plist`, describe the changes in `scripts/release-notes.md`, and push that to `main`.
2. Run `go test ./...` in `daemon`, then `scripts/build-app.sh --package`. Check it with `hdiutil verify dist/PageDock.dmg`, and with
   `lipo -archs` on the app and its helper, which both need `x86_64 arm64`.
3. Try the app from that DMG with a throwaway library.
4. Publish that same file. `commit` is the pushed commit it was built from:

   ```sh
   gh release create v0.0.0 dist/PageDock.dmg --target "$commit" --title "PageDock 0.0.0" --notes-file scripts/release-notes.md
   ```

5. Download the DMG from the release, compare its checksum and try it once more.
6. Add new features to the README once they are released.

The **Release** workflow does steps 2 and 4 on GitHub, for when no Mac is at hand. It can wait a long time for a runner.

## Third-party software

See [docs/third-party.md](docs/third-party.md).
