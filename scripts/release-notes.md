PageDock hosts HTML pages and AI artifacts on your Mac, sorted into categories and folders, and works offline.

**Download `PageDock.dmg` below.** It needs macOS 14 or later and runs on Apple silicon and Intel.

### New in 0.0.7

- All pages share one port. Each page has an address of its own, such as `http://<id>.localhost:8080/`, instead of a port of its own. Old links still work, and the first visit in a browser brings along what a page saved there.
- If another app uses PageDock's port, PageDock says which one and uses the next free port. It returns to its own port the next time it starts with that port free.
- Opening PageDock twice brings the open copy to the front.

### Opening it the first time

This build isn't signed with an Apple Developer ID or notarized, so macOS blocks it the first time.

1. Open the DMG and drag PageDock to Applications.
2. Open PageDock. macOS says it can't check the app. Close that message.
3. Go to **System Settings > Privacy & Security**, scroll down, and choose **Open Anyway** next to PageDock.
4. Confirm, and PageDock opens. Later launches don't ask again.

Your pages and settings are kept outside the app, so replacing it with a newer version keeps them.
