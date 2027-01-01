# Architecture

How PageDock works inside, and why. [CONTRIBUTING.md](../CONTRIBUTING.md) has the build steps and what each folder holds, and
[DESIGN.md](../DESIGN.md) covers the interface.

## Three parts

**The app** (`app/`, SwiftUI) shows the library and sends the person's changes. `Store` holds the state the views read.
`ControlPlane` starts the helper that is bundled in the app, and reads one line from it with an address and a token.

**The helper** (`daemon/`, Go) owns the library. It has a control API on `127.0.0.1` with a random port. Every request needs
the token, which is new at each launch, so hosted pages and websites can't control PageDock. After a change the API answers with
the whole new state, and it pushes events (`GET /v1/events`) so the app also sees what agents and files did.

**Caddy** serves the pages. It runs inside the helper, not as a separate program. The `host` package turns the library into a
Caddy configuration and loads it when it differs from the last one. Four small handlers of our own count requests, take notices from agents, collect
reports about internet use, and list the library for a browser.

The helper stops when its standard input closes, so a crash of the app never leaves it running. A lock file keeps two helpers from
writing to one library.

## Where data lives

| Place | What it holds |
| --- | --- |
| `~/Library/Application Support/PageDock/library.json` | Settings, categories, folders, pages and their versions |
| `…/PageDock/pages/<page id>/v<n>/` | The files of each version |
| `…/PageDock/Removed/` | Deleted files, until the app moves them to the Trash |
| `…/PageDock/caddy/`, `…/PageDock/lock` | Caddy's storage, and the lock |
| `~/PageDock` | The drop folder at first. People can choose another one. |
| `~/.pagedock/config.json` | The drop folder and addresses, for agents. Written by PageDock, so edits don't last. |
| `~/.pagedock/migrate.md` | The instructions for an agent that imports existing pages |
| `~/.claude/skills/pagedock`, `~/.agents/skills/pagedock` | The skill, if the person installs it |
| The app's preferences | What is only about the window: size, sidebar, last page, notices |
| The Caches folder | Thumbnails, which can be made again |

All of it is outside the app, so replacing the app keeps it. `library.json` is written to a temporary file and then renamed, so
it is never half written. There is no version number or migration in it: a new field must mean "as before" when it is missing.
Before a release, open a library from the last versions with the new one and compare.

## How a page comes in

1. It arrives through the drop folder, the window, the clipboard, the Claude app's cache, or a linked folder.
2. `ingest` copies it into a temporary folder in the library and finds its main file, title and `pagedock:` tags.
3. Scripts, styles, fonts and images from the web are saved in `_offline` next to the page, and the page is changed to use them.
4. The copy becomes a new version. Saves from the drop folder within 2 minutes count as one version. 20 versions are kept unless the person chooses otherwise.
5. Caddy serves the version, and the app gets an event.

In the drop folder, a folder with an `index.html` is one page, and other folders are categories and folders. Writing to the same path
again updates the same page. Where the person has filed a page wins over where its file is.

A linked folder is served in place, with no copy and no versions. Deleting its page leaves the folder alone.

## Addresses

- The library is at `localhost:8080`, or the next free port the first time.
- Each page has a port from 42000 up, which it keeps unless another app takes it.
- `localhost:8080/p/<id>` is the link to give out. It survives renaming, moving and a new port.
- `localhost:8080/<category>/<folder>/<page>/` is readable, and changes with the page's place.

Both forms on port 8080 only forward to the page's own port.

## Staying up to date

The system reports changes in the drop folder and in linked folders. PageDock also looks by itself, for what wasn't reported.

| | Looks by itself | Between updates |
| --- | --- | --- |
| The app is active, or changes came in the last 5 minutes | every 2 seconds | no wait |
| After that | every minute | at least 15 seconds |

A file is read once it has been unchanged for 0.7 seconds, or after 5 seconds of constant writing. A notice from an agent is handled at
once in any case. When looking takes long, PageDock looks less often. It watches up to 5,000 files in linked folders and looks at the rest.

## What still needs the internet

PageDock combines three signs: files it couldn't save, web requests it finds in the page's code, and what browsers report while the
page runs. The reports come from a Content Security Policy that blocks nothing and only reports.

## Decisions

**A Go helper instead of everything in Swift.** Caddy is Go, so it can run in-process with our own handlers. The rules can also be
tested on any computer, without building the app.

**One port for each page.** Browsers separate pages by origin, and the port is part of it. On one shared address, a script in any page
could read every other page and its saved data. Pages come from many AIs, so they aren't trusted.

**A drop folder and one request, instead of an integration for each AI.** Every agent can write a file and run `curl`. If PageDock isn't
running, the file waits until it is. The request accepts no content and only works for programs on this Mac, which is why it needs no token.

**Copies and versions.** A page must survive its chat, its tool and its original file. Linked folders are the exception, for work in progress.

**Saving web files at import.** Many artifacts load libraries from a CDN. Without this they would break offline, which is the reason PageDock exists.

**Reading the Claude app's cache.** It is the only way to bring in opened artifacts without an agent. The cache also holds private
things, so PageDock reads it only on request, never writes to it, opens nothing outside the cache folder, and keeps and logs nothing about
other entries. The format isn't documented, so anything unexpected is skipped. Artifacts that were never opened on this Mac, or whose content
stays on claude.ai, need an agent with the import prompt.

**Copy for Agent gives a file to edit.** Only files in the drop folder and linked folders are read for changes. If a page has no such file, PageDock puts a
copy in the drop folder and ties the page to it, so that an edit updates the same page.

**Slowing down in the background.** Updates are immediate where someone sees them. After 5 quiet minutes in the background, saving power matters more.

**No App Sandbox.** PageDock reads folders the person names, writes skills for other tools and reads the Claude app's cache. Turning the sandbox on
later would also move the library to another place.

**Notices in the window, and below the notch only on request.** A page must never take the focus or interrupt typing.

**Compact by default, in English.** The first version was too large on screen. People can choose Comfortable.

**Settings on one page of the main window.** Everything is in sight at once, in two columns that become one when the window is narrow, with Activity below.
Activity is for checking on things now and then, so it doesn't need a place in the sidebar.

**A DMG in GitHub Releases.** It is built by a workflow, for Apple silicon and Intel. Without a Developer ID, macOS blocks the first launch. Signing later won't
touch the library, as long as the bundle identifier and the folders above stay the same.

## Testing

- The Go tests cover the library, importing, hosting, the cache reader and live updates. For the cache, `claudecache.WriteForTest` makes up entries.
- `PAGEDOCK_DATA` and `PAGEDOCK_HOME` point the app at a throwaway library and home folder. `PAGEDOCK_HELPER` points it at another helper.
- `PAGEDOCK_NOTCH=180x32` draws a camera notch of that size on a screen without one, for the notices below it.
- CI runs `scripts/screenshots.sh` with sample pages and keeps the pictures with the run. That script changes system settings, so use it only in CI.

## Not decided yet

- The differences in the table at the end of [DESIGN.md](../DESIGN.md#implementation-alignment).
- Signing with a Developer ID, and updates from inside the app.
