# Working on PageDock

PageDock is a native macOS app that keeps the HTML pages that AI tools make: Claude artifacts, reports, prototypes, small games.
It hosts them on the person's own Mac, sorts them into categories and folders, and finds them again. It must work without
internet, without an account, and with pages from any AI.

Read these when your work touches them:

- [docs/architecture.md](docs/architecture.md): how the parts work, what each folder holds, and why they were built this way
- [DESIGN.md](DESIGN.md): the interface. Read it before any change to what people see.
- [`daemon/manager/SKILL.md`](daemon/manager/SKILL.md): what other agents are told about saving pages here

## How it fits together

```
SwiftUI app  ── token-protected API, random port ──▶  Go helper (daemon/)  ── runs in-process ──▶  Caddy file server
     ▲  live events                                    library, versions, search                    pages on localhost
                                                       ▲
                            agents: write a file to the Vault, then POST /_pagedock/notify
```

- The app shows things and asks for changes. The helper owns the library and every rule about it. Put logic in the helper.
- The app starts the helper and the helper ends with it. Only one helper can use a library at a time.
- Every page has its own address, `<id>.localhost`, on one shared port, so the scripts of one page can't read another page. Cookies aren't private to a page in Safari, so never trust an unsigned one.

## Never break an update

People replace the app and expect everything to be there. Keep these as they are:

- The bundle identifier `com.t1anz0ng.pagedock`, and App Sandbox off.
- `~/Library/Application Support/PageDock` (the library), `~/.pagedock/config.json` (what agents read), and the default Vault `~/PageDock`.
- Field names and meanings in `library.json`. New fields need a zero value that means "as before". There is no migration step. Filling the Vault only adds files, and 0.0.6 can still open the library.
- The names of app preferences, page ids, page ports, and links of the form `/p/<id>`.
- `/_pagedock/notify`, its answer, and the keys in `config.json`. Installed copies of the skill depend on them.

## Decisions to keep

The reasons are in [docs/architecture.md](docs/architecture.md#decisions).

- The Vault holds a file for every page except linked ones, and the library keeps its own copy of each version. Never leave a page with only one copy, and never replace a file that PageDock didn't write.
- Originals are never changed or moved by an import. Deleted pages go to the Trash.
- The Claude app's cache is read only when the person asks, read-only, and only for artifacts. Never log what else is in it.
- Pages are open to this Mac only until the person turns sharing on.
- Changes show at once while the app is active. In the background PageDock slows down after 5 minutes without changes.
- The interface, samples and pictures are in English only.
- The interface is Compact by default. Shorten a label before you widen a window.
- Settings is one page inside the main window, with Activity at the bottom. No tabs and no window of its own.

Still open, so ask before you build on them:

- The table at the end of DESIGN.md lists where the app and the design differ. Those are proposals, not tasks.
- The app has no Developer ID signature yet.

## Working rules

- Work on a Mac, not in the cloud: write, build and test there.
- Each piece of work gets its own branch and worktree inside the repository, for example `git worktree add .worktree/toasts -b toasts`. Git ignores `.worktree/`. Start work that doesn't depend on other work right away, without waiting for a release.
- When the checks below pass, put the change on `main` as one commit and push it, without force. Don't wait for CI, which only runs alongside. If `main` has moved, rebase and check again.
- After that, remove the worktree and its local branch: `git worktree remove .worktree/toasts && git branch -D toasts`.
- Work that depends on another piece starts from that piece's branch.
- Keep changes to files that other branches also edit small.
- Every control works through the accessibility tree alone, for VoiceOver and for agents that operate the app. Give a new one a name
  without its value, its value or selected state, and a fixed `accessibilityIdentifier` like those around it, such as `page-read`.
  What a tap, double click, drag or hover does also needs an accessibility action or a button that stays in the tree.
  Hide decorative images and covered layers from it.
- Dragging columns and collapsing the sidebar have to stay smooth. Before you change what moves then, read
  [Keeping the window smooth](docs/architecture.md#keeping-the-window-smooth).
- Every commit has this author and committer: `t1anz0ng <3898642+t1anz0ng@users.noreply.github.com>`.
- Commits, pull requests and release notes carry no AI attribution: no `Co-Authored-By`, no "Generated with" line and no session links.
- No pull requests on GitHub for now. If a change had to come from the cloud on a temporary branch, put it on `main` the same way and delete that branch on GitHub right after.
- Never merge with GitHub's merge button or its API, because GitHub writes its own author and committer into the commit.
- Only the branch that is being released changes `scripts/Info.plist` and `scripts/release-notes.md`. Release only when the maintainer says so.
- Build and publish a release on the Mac, not with the GitHub workflow: [the steps](#release).
- This repository is public. Never commit secrets, private details, or the content of anyone's artifacts. Tests use made-up pages.

## Before you push

- While you work, run only the Go tests that your change affects, for example `go test ./manager -run Vault` in `daemon`. Skip them when nothing in `daemon` changed.
- Before a Go change goes onto `main`, run `go vet ./... && go test ./...` once. Go reuses the results of packages that didn't change, so don't add `-count=1` or clear the cache without a reason.
- Build the app as described [below](#build). Look at the screens you changed in both sizes and in dark mode. CI also takes pictures of every screen.
- Never test with a real library. Start the app with `PAGEDOCK_DATA` and `PAGEDOCK_HOME` set to throwaway folders. Don't run `scripts/screenshots.sh` on a Mac that someone is using, because it takes over the screen and changes system settings.

## Build

You need macOS 14 or later, Go (see `daemon/go.mod` for the version) and Xcode or its Command Line Tools.

```sh
scripts/build-app.sh
open dist/PageDock.app
```

`scripts/build-app.sh --package` makes `dist/PageDock.dmg` for Apple silicon and Intel. It needs Xcode.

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
