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
go vet ./... && go test ./...
```

On each pull request, CI also builds the app and takes pictures of each screen with `scripts/screenshots.sh`.
The pictures in the README show its sample pages.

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

[docs/architecture.md](docs/architecture.md) explains how these fit together, and why they work the way they do.

## How pages get in and out

- PageDock watches the drop folder. An agent can also send a request after it writes a page, and gets the page's link back:

  ```sh
  mkdir -p ~/PageDock/Work/Reports
  cp report.html ~/PageDock/Work/Reports/
  curl -X POST http://localhost:8080/_pagedock/notify
  ```

- Changes show at once while PageDock is the active app, and in the background until nothing has changed for 5 minutes. After that it updates at most every 15 seconds until you come back, to save power. A request always shows the page at once.
- `~/.pagedock/config.json` always holds the current drop folder and address. The full instructions for agents are in [`SKILL.md`](daemon/manager/SKILL.md).
- Each page has a port of its own, so a script in one page can't read another page or its saved data. Addresses such as `localhost:8080/work/reports/sales/` forward to it.
- Files and folders whose names start with a dot are never served.

## Release

1. Set the new version in `scripts/Info.plist` and describe it in `scripts/release-notes.md`.
2. Run the **Release** workflow. It builds the DMG and attaches it to the run, so that someone can try it.
3. Run the **Publish** workflow to release that same file.
4. Add new features to the README once they are released.

## Third-party software

See [docs/third-party.md](docs/third-party.md).
