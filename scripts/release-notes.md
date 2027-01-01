PageDock hosts HTML pages and AI artifacts on your Mac, sorted into categories and folders, and works offline.

**Download `PageDock.dmg` below.** It needs macOS 14 or later and runs on Apple silicon and Intel.

### New in 0.0.6

- **Copy for Agent** (⌥⌘C) copies a page's title, link and the file to edit, ready to paste into an agent's chat. A page without a file in the drop folder gets one there.
- A short notice appears when a page arrives or the server fails. **Settings > General > Notifications** can show it below the camera notch instead.
- Changes show at once while PageDock is the active app, and in the background until nothing has changed for 5 minutes. After that it updates at most every 15 seconds until you come back, to save power. Requests from agents always show at once.
- Linked folders now refresh by themselves.
- The list of artifacts from the Claude app opens inside the setup and Settings windows, with one line for each design. Open a design to choose its boards.
- Boards imported from a Claude design are named after the design and the board.
- **Settings** is now one page in the main window instead of a window with tabs. Activity moved there from the sidebar, so ⌘5 no longer opens it. **Show activity** in the server's window does.
- PageDock is now open source under the MIT License. The app carries the license texts of the software built into it.

### Opening it the first time

This build isn't signed with an Apple Developer ID or notarized, so macOS blocks it the first time.

1. Open the DMG and drag PageDock to Applications.
2. Open PageDock. macOS says it can't check the app. Close that message.
3. Go to **System Settings > Privacy & Security**, scroll down, and choose **Open Anyway** next to PageDock.
4. Confirm, and PageDock opens. Later launches don't ask again.

Your pages and settings are kept outside the app, so replacing it with a newer version keeps them.
