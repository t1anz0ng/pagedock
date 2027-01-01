# Architecture

How PageDock works inside, and why. [AGENTS.md](../AGENTS.md) has the build and release steps, and
[DESIGN.md](../DESIGN.md) covers the interface.

## Three parts

**The app** (`app/`, SwiftUI) shows the library and sends the person's changes. `Store` holds the state the views read.
`ControlPlane` starts the helper that is bundled in the app, and reads one line from it with an address and a token.

**The helper** (`daemon/`, Go) owns the library. It has a control API on `127.0.0.1` with a random port. Every request needs
the token, which is new at each launch, so hosted pages and websites can't control PageDock. After a change the API answers with
the whole new state, and it pushes events (`GET /v1/events`) so the app also sees what agents and files did.

**Caddy** serves the pages. It runs inside the helper, not as a separate program. The `host` package turns the library into a
Caddy configuration and loads it when it differs from the last one. Small handlers of our own count requests, take notices from agents, collect
reports about internet use, carry saved data to new addresses, and list the library for a browser.

The helper stops when its standard input closes, so a crash of the app doesn't leave it running. A lock file keeps two helpers from
writing to one library. If one outlived its app anyway, the next one ends it. If the app is open, that copy comes to the front and the new
one quits. PageDock never ends a process that isn't the holder of this lock and the same program.

## Where the code is

| Path | What it does |
| --- | --- |
| `app/` | The SwiftUI app. Colours and panel style are in `Theme.swift`. |
| `daemon/library` | Data model and organising rules |
| `daemon/claudecache` | Finds artifacts in the Claude desktop app's cache, when asked to |
| `daemon/ingest` | Reads files, folders and zips, turns React code into pages, saves web files for offline use, and finds what still needs the internet. `web/` holds the unchanged files of React and Tailwind that go into those pages. |
| `daemon/host` | Caddy configuration and the request log |
| `daemon/manager` | Library on disk, versions, search, Vault, skill |
| `daemon/api` | Local API for the app, protected by a token that changes at each launch |
| `examples/` | Made-up pages that the pictures in the README show. `scripts/screenshots.sh` uses them as its library, and adds the ones in `scripts/screenshots/` on the way. |

## Where data lives

| Place | What it holds |
| --- | --- |
| `~/Library/Application Support/PageDock/library.json` | Settings, categories, folders, pages and their versions |
| `…/PageDock/pages/<page id>/v<n>/` | The files of each version |
| `…/PageDock/Removed/` | Deleted files, until the app moves them to the Trash |
| `…/PageDock/caddy/`, `…/PageDock/lock` | Caddy's storage, and the lock |
| `~/PageDock` | The Vault at first: a file for every page except linked ones. People can choose another folder. |
| `…/.pagedock/` in the Vault | `vault.json` with ids, titles, tags, notes and places, and `ready/` with pages that are shown differently from their file |
| `~/.pagedock/config.json` | The Vault (`dropDir`, and `vaultDir` with the same value) and addresses, for agents. Written by PageDock, so edits don't last. |
| `~/.pagedock/migrate.md` | The instructions for an agent that imports existing pages |
| `~/.claude/skills/pagedock`, `~/.agents/skills/pagedock` | The skill, if the person installs it |
| The app's preferences | What is only about the window: size, sidebar, column widths, last place, notices |
| The Caches folder | Thumbnails, which can be made again |

All of it is outside the app, so replacing the app keeps it. `library.json` is written to a temporary file and then renamed, so
it is never half written. A new field must mean "as before" when it is missing. For example, without `format` the pages had only ports.
Before a release, open a library from the last versions with the new one and compare.

## How a page comes in

1. It arrives through the Vault, the window, the clipboard, the Claude app's cache, or a linked folder.
2. `ingest` copies it into a temporary folder in the library and finds its main file, title and `pagedock:` tags.
3. Scripts, styles, fonts and images from the web are saved in `_offline` next to the page, and the page is changed to use them.
4. The copy becomes a new version. Saves from the Vault within 2 minutes count as one version. 20 versions are kept unless the person chooses otherwise.
5. Caddy serves the version, and the app gets an event.

In the Vault, a folder with an `index.html` is one page, and other folders are categories and folders. Writing to the same path
again updates the same page. Where the person has filed a page wins over where its file is.

A linked folder is served in place, with no copy and no versions. Deleting its page leaves the folder alone.

**React code.** AI chats often answer with one React component. `react.go` compiles it with esbuild, which is built into the helper, and puts everything into one
`index.html`. React and Tailwind come with PageDock. Other libraries and the parts of shadcn/ui are downloaded while the page is made, so the page itself works offline.
The code stays beside it as `source.tsx` or `source.jsx`. When that file is edited in the Vault, PageDock makes the page again
and replaces the `index.html` beside it. Only pasted code and files that the person adds
are converted: a loose `.jsx` or `.tsx` file in the Vault is left alone, because it may be part of something else, and an agent that reports one is told to save HTML.

**Projects.** `project.go` recognises source that still has to be built, such as a Vite or Next.js app, and says so instead of adding a blank page. If the built folder is there, that is used.
PageDock never runs a project's own scripts. Pages that are in the library already aren't checked.

## The Vault

`vault.go` keeps the Vault in line with the library. The field names in the code still say "drop", because `library.json` and `config.json` keep theirs.

- A page that comes in another way gets a file there soon after. The copy is made in `.pagedock/tmp`, compared with the original, renamed into place, and then
  saved in the library. An interrupted copy is recognised by its path and content, so this can stop anywhere. Older libraries are filled the same way.
- None of this counts as a new version or shows up as activity.
- Filing a page elsewhere in PageDock moves its file. The old path is remembered, so an agent that saves there again updates the same page.
  If it saves only some files of a page that is a folder, they join the others.
- A file that is moved or renamed by hand is recognised by its content, and the page follows it. If that isn't clear, it becomes a new page.
  The old path is remembered here too.
- Old paths of categories and folders are remembered as well (`formerPlaces`, in `places.go`). A new page that is written there goes to where the folder is now, and its file
  is moved there. Nothing is replaced: a second file with the same name gets a number.
- A folder counts as renamed or moved by hand when it is gone and its pages are together in a folder that PageDock doesn't know. The category or folder then keeps its details.
- An old path ends when a category or folder really uses it: one that is created in PageDock, one that is renamed to it, or one that an existing page is moved into by hand.
  A new file in a new folder with an old name can't be told from what an agent writes, so it goes to where the folder is now.
- A file that is deleted by hand leaves the page in PageDock, marked. If the whole folder is away, nothing counts as deleted and nothing is written. The person can create it again
  with all pages, under their earlier names, or choose the place it was moved to.
- The `index.html` that PageDock makes from React code carries a seal, which is a sum of its content. If someone edits that file, the seal is wrong and PageDock never replaces it: the page
  shows the edit until the code is edited, and from then on what is made from the code. `converted.go` also catches up after a start, and never makes a version of what it wrote itself.
- PageDock only replaces files that it wrote itself. If a page shows something else than its file, `ready/` has what it shows.
- A copied Vault can be opened on another Mac: `vault.json` gives the pages their ids, details and places again. Older versions stay behind.
- Two Macs can't use one Vault at the same time.
- Files and folders whose names start with a dot are never served.

## The skill

PageDock updates an installed skill only if it is the unchanged text of some release, and keeps a copy that the person edited.
`shippedSkills` in `daemon/manager/skill.go` lists those texts. When you change `SKILL.md`, a test tells you what to add there.

## Addresses

- The library is at `localhost:8080`, or the next free port the first time.
- Each page is at `<id>.localhost:8080`, on the same port.
- `localhost:8080/p/<id>` is the link to give out. It survives renaming and moving, and works on every version of macOS.
- `localhost:8080/<category>/<folder>/<page>/` is readable, and changes with the page's place.

The last two only forward to the page's own address.

Pages also get a port of their own, from 42000 up, where names don't work: on macOS 14 and 15, where Safari can't open them, and for other
devices while the library is shared on the local network. Pages from before 0.0.7 also answer on their old port, which forwards to the name.

If another app holds the library's port at start, PageDock uses the next free one until hosting starts again. Then it tries the chosen port first.

**Saved data.** A browser keeps what a page saves under the page's address, and only a script at that address can read it. So on a browser's
first visit to a new address, PageDock sends it past the old one, where a script hands the data over. The original stays. If there is different
data at both addresses, the page asks which to use. Data that can't be copied keeps the page at its old port in that browser.
`daemon/host/collect.go` has the details.

## Staying up to date

The system reports changes in the Vault and in linked folders. PageDock also looks by itself, for what wasn't reported.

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

**One port, and a name for each page.** Browsers separate pages by origin, and the host name is part of it. On one shared address, a script in
any page could read every other page and its saved data. Pages come from many AIs, so they aren't trusted. Until 0.0.6 each page had a port
instead. Cookies are the exception: Safari lets a page set one for all `localhost` addresses, so PageDock signs its own and ignores others.

**The macOS version decides whether names are used.** On macOS 14 and 15 the lookup can depend on the network's DNS server. Checking it live could
change a page's address between networks, and hide what the page saved.

**A busy port is replaced only for now.** Links and saved data belong to the chosen port, so PageDock goes back to it when it can.

**The Vault and one request, instead of an integration for each AI.** Every agent can write a file and run `curl`. If PageDock isn't
running, the file waits until it is. The request accepts no content and only works for programs on this Mac, which is why it needs no token.

**Every page in the Vault, and in the library too.** One folder to back up or move is easy to understand. Files there can be edited or deleted by anyone, so the
library keeps its own copies and serves those. On one APFS disk, a file clone takes little extra space.

**Copies and versions.** A page must survive its chat, its tool and its original file. Linked folders are the exception, for work in progress.

**Saving web files at import.** Many artifacts load libraries from a CDN. Without this they would break offline, which is the reason PageDock exists.

**React is compiled in the helper, not in the page.** A compiler in every page would be slow and large. esbuild is Go, so it adds about 5 MB to the helper for each kind of processor
and needs no Node. It only translates and combines code, and runs none of it.

**Tailwind runs in the page.** It looks for the classes a page uses while it runs, so it has to be there. It is added only if the code seems to use it. This is version 4, because the older
browser version isn't published as a package. `react.go` translates what differs most from version 3.

**Library versions for React code.** Some libraries are pinned to the versions AI tools write for. The others use their newest version.

**Reading the Claude app's cache.** It is the only way to bring in opened artifacts without an agent. The cache also holds private
things, so PageDock reads it only on request, never writes to it, opens nothing outside the cache folder, and keeps and logs nothing about
other entries. The format isn't documented, so anything unexpected is skipped. Artifacts that were never opened on this Mac, or whose content
stays on claude.ai, need an agent with the import prompt.

**Copy for Agent gives a file to edit.** Only files in the Vault and linked folders are read for changes. If a page has no such file, PageDock puts a
copy in the Vault and ties the page to it, so that an edit updates the same page.

**Slowing down in the background.** Updates are immediate where someone sees them. After 5 quiet minutes in the background, saving power matters more.

**No App Sandbox.** PageDock reads folders the person names, writes skills for other tools and reads the Claude app's cache. Turning the sandbox on
later would also move the library to another place.

**Notices in the window, and below the notch only on request.** A page must never take the focus or interrupt typing.

**Compact by default, in English.** The first version was too large on screen. People can choose Comfortable.

**Settings on one page of the main window.** Everything is in sight at once, in two columns that become one when the window is narrow, with Activity below.
Activity is for checking on things now and then, so it doesn't need a place in the sidebar.

**A DMG in GitHub Releases.** It is built by a workflow, for Apple silicon and Intel. Without a Developer ID, macOS blocks the first launch. Signing later won't
touch the library, as long as the bundle identifier and the folders above stay the same.

## Keeping the window smooth

Dragging a column and collapsing the sidebar should keep up with a 120 Hz display, which leaves 8 ms for each step. What made them
slow, and what to keep in mind:

- Whatever reads a width is built again at every step. So only `ColumnWidth` and the small views in `Columns.swift` read it, and the
  columns themselves are only laid out again. A view that reads `Columns.shared.width` in a large `body` undoes this.
- `store.pages(in:)` keeps its sorted lists until the library changes. The sidebar asks for one per row.
- SwiftUI's animation of a width this large reached about half of the refreshes. `Columns` moves the edge itself, with a display link.
- `ViewThatFits` lays out all its candidates at every step. The preview's toolbar measures them once instead (`Natural` in `DetailView.swift`).
- Every `NSViewRepresentable` in a row costs layout time. `Tip` adds its view only while the pointer is there.
- Work that moves everything, such as another number of cards side by side, waits until the column is still.

`withAnimation` has no effect on a value in `@AppStorage`. Put `.animation(_:value:)` around what the value changes.

macOS puts the window's buttons back to its own place at times, for example when a recording of the window starts. `WindowButtons`
watches for that and moves them again.

To measure, use a release build and a library of a few hundred made-up pages. Count the refreshes that a `CADisplayLink` on the main
thread misses while the edge moves, and compare with the build before the change in the same minutes, because other programs change the
numbers. Then record the window and look at the single frames: a good frame rate doesn't show that something blinks.

## Testing

- The Go tests cover the library, importing, hosting, the cache reader and live updates. For the cache, `claudecache.WriteForTest` makes up entries.
- `PAGEDOCK_DATA` and `PAGEDOCK_HOME` point the app at a throwaway library and home folder. `PAGEDOCK_HELPER` points it at another helper.
- `PAGEDOCK_NOTCH=180x32` draws a camera notch of that size on a screen without one, for the notices below it.
- CI runs `scripts/screenshots.sh` with sample pages and keeps the pictures with the run. That script changes system settings, so use it only in CI.

## Not decided yet

- The differences in the table at the end of [DESIGN.md](../DESIGN.md#implementation-alignment).
- Signing with a Developer ID, and updates from inside the app.
