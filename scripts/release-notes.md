PageDock hosts HTML pages and AI artifacts on your Mac, sorted into categories and folders, and works offline.

**Download `PageDock.dmg` below.** It needs macOS 14 or later and runs on Apple silicon and Intel.

### New in 0.0.7

**The first time you open this version, your pages are copied to the Vault and get their new addresses.** Nothing is removed, and 0.0.6 can still open your library afterwards.

- **Vault** is the new name of the drop folder, and every page now has a file in it, except linked folders. It is `~/PageDock` unless you chose another folder, and **Settings > AI Tools** shows it. To back up your pages, or to move them to another Mac, copy that one folder. Older versions stay in PageDock's library.
- Filing a page elsewhere moves its file too, and a file you rename or move in Finder stays the same page. If you delete a file, PageDock keeps the page and offers to put it back.
- **All pages share one port.** Each page has an address of its own, such as `http://<id>.localhost:8080/`. Old links still work, and the first visit in a browser brings along what a page saved there. On macOS 14 and 15, and for other devices on your network, pages also keep a port of their own.
- If another app uses PageDock's port, PageDock says which one and uses the next free port. It returns to its own port the next time it starts with that port free.
- Opening PageDock twice brings the open copy to the front.

### Opening it the first time

This build isn't signed with an Apple Developer ID or notarized, so macOS blocks it the first time.

1. Open the DMG and drag PageDock to Applications.
2. Open PageDock. macOS says it can't check the app. Close that message.
3. Go to **System Settings > Privacy & Security**, scroll down, and choose **Open Anyway** next to PageDock.
4. Confirm, and PageDock opens. Later launches don't ask again.

Your pages and settings are kept outside the app, so replacing it with a newer version keeps them.
