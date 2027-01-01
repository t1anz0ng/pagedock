# Working on PageDock

[README.md](README.md) says what PageDock does. [CONTRIBUTING.md](CONTRIBUTING.md) says how to build it and what each folder holds.
For work on the interface, read [DESIGN.md](DESIGN.md) first. The table at its end lists where the app differs. Those are
proposals, so don't change the app for them unless asked.

## Work in parallel

- Start work that doesn't depend on other work right away. Don't wait for the version that is being released.
- Give each piece its own branch and its own worktree, for example `git worktree add ../pagedock-toasts -b toasts`.
- Work that depends on another piece starts from that piece's branch. Say so in the pull request.
- Keep changes to files that other branches also edit small.
- Only the branch that is being released changes `scripts/Info.plist` and `scripts/release-notes.md`.

## Before you push

- Run `go vet ./... && go test ./...` in `daemon`.
- The app needs macOS to build: `scripts/build-app.sh`. If you can't build it, CI does on each pull request.
- Text in the interface is in English.

## Commits and pull requests

- Every commit has this author and committer: `t1anz0ng <3898642+t1anz0ng@users.noreply.github.com>`.
- Commit messages, pull requests and release notes carry no AI attribution: no `Co-Authored-By`, no "Generated with" line and no session links.
