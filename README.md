<div align="center">

<img src="assets/icon.png" width="128" height="128" alt="PageDock icon">

# PageDock

**A home on your Mac for the pages your AI tools make.**

Keep Claude artifacts, ChatGPT canvases, reports, prototypes and small games in one library.<br>
Sort them, search inside them, and open them without internet.

[![Latest release](https://img.shields.io/github/v/release/t1anz0ng/pagedock?label=release)](https://github.com/t1anz0ng/pagedock/releases/latest)
![macOS 14 or later](https://img.shields.io/badge/macOS-14%2B-blue)

[Download](https://github.com/t1anz0ng/pagedock/releases/latest) · [Features](#features) · [Supported tools](#supported-tools) · [Getting started](#getting-started) · [Contributing](CONTRIBUTING.md)

</div>

![The PageDock library: categories on the left, and every page as a card with its picture](docs/images/library.png)

## Features

### Collect

- **Add pages your way.** Drop HTML files, folders or zips on the window, or paste HTML with <kbd>⇧</kbd><kbd>⌘</kbd><kbd>V</kbd>.
- **React code works too.** Paste a component, or add a `.jsx` or `.tsx` file, and PageDock makes it a page that works offline.
- **Let your agent save them.** Claude Code, Codex, Cursor, Gemini CLI and others can put a page in PageDock and give you its link.
- **Ask for a change in any chat.** Copy for Agent copies a page's title, link and file, so an agent knows what to edit.
- **Bring in what you already have.** Import artifacts from the Claude app, or let an agent find pages on your Mac and in your Claude account.

### Organize and find

- **Categories and folders**, plus favorites, tags and notes. New pages without a place wait in the Inbox.
- **Make categories your own** with a color and an icon or emoji. The pencil next to a category or folder edits it.
- **File pages with one key.** Press <kbd>1</kbd> to <kbd>9</kbd> in the list to move a page to that category, with Undo if it was the wrong one.
- **Browse by looks.** Your pages show as large cards, grouped by date or category. Open one, and the others stay in a list beside it.
- **Search everything** with <kbd>⌘</kbd><kbd>K</kbd>, including the text inside your pages.
- **See where a page came from**, such as Claude, ChatGPT, Gemini, Cursor or Kimi.
- **All your pages in one folder.** Every page has a file in the Vault. Copy that folder to back up your pages or move them to another Mac.
- **Go back to an earlier version.** PageDock keeps the latest 20 versions of a page, or as many as you choose.

### Open anywhere

- **Works offline.** PageDock saves the scripts, styles, fonts and images a new page loads from the web, and tells you if the page still needs internet.
- **Live preview** in desktop, tablet and phone sizes. It refreshes when the page changes.
- **Arrange the window your way.** Collapse the sidebar to a strip of icons, and drag the edges of the columns.
- **Know when a page arrives.** A short notice shows it, in the window or below the camera notch.
- **A local link for every page**, which keeps working when you rename or move the page.
- **On your phone too.** Turn on sharing, then scan a QR code on the same Wi-Fi.

### Private

- Your library stays on your Mac, and no account is needed.
- Only this Mac can open your pages until you turn on sharing.
- Each page has its own browser storage, separate from the other pages.

| Find any page with ⌘K | Know what still needs internet | Dark mode |
| :---: | :---: | :---: |
| ![Quick open, showing pages and folders that match](docs/images/quick-open.png) | ![A page marked as needing internet for live data](docs/images/needs-internet.png) | ![A page open beside the list, in dark mode](docs/images/dark.png) |

The pages in these pictures are in [`examples/`](examples), ready to try.

## Supported tools

Any tool that gives you an HTML file works with PageDock. This is how to bring pages in from the popular ones:

| Tool | How to bring pages in | Status |
| --- | --- | --- |
| **Claude Code, Codex, Gemini CLI** | [Add the skill](#connect-your-ai-tools), then ask for the page to be saved to PageDock | ✅ Direct |
| **Claude artifacts** | [Import](#import-existing-pages) them, or export one as HTML and add the file | ✅ Import |
| **Claude Design** | Import designs you opened in the Claude app, or export one as standalone HTML and add the file | ✅ Import |
| **Google Antigravity** | Add the skill and ask, or choose **Export Artifact** on an HTML artifact and add the file | ✅ Direct |
| **Cursor** (now Grok Build) | Add the skill, then ask for an HTML page instead of a canvas | ✅ Direct |
| **Cursor canvas** | It needs Cursor to work. Ask the agent to make it again as an HTML page. | ❌ Not yet |
| **ChatGPT** | Copy the HTML or React code and press <kbd>⇧</kbd><kbd>⌘</kbd><kbd>V</kbd> in PageDock | 🟡 By hand |
| **Gemini Canvas** | Copy the code from the **Code** view and press <kbd>⇧</kbd><kbd>⌘</kbd><kbd>V</kbd> in PageDock | 🟡 By hand |
| **v0, Lovable, Manus** | Download the code, build it as a static site, and add the built folder. Apps that need a server don't work. | 🟡 After a build |

React code has to be one component in one file. For anything larger, ask the tool for one HTML file. Parts of a page that use the tool's own
AI, accounts or online data may stop working outside that tool. [More about each tool](docs/ai-tools.md)

## Install

PageDock needs **macOS 14 or later** and runs on Apple silicon and Intel.

1. Download `PageDock.dmg` from the [latest release](https://github.com/t1anz0ng/pagedock/releases/latest).
2. Open it and drag PageDock to **Applications**.
3. Open PageDock. macOS blocks it the first time, so close that message.
4. Go to **System Settings > Privacy & Security**, scroll down, and choose **Open Anyway** next to PageDock.

> [!NOTE]
> Steps 3 and 4 are needed once, because PageDock isn't signed with an Apple Developer ID yet.

To update, replace the app with the newer version. Your pages and settings are kept.

## Getting started

### Connect your AI tools

1. Open **Settings > AI Tools**.
2. Next to **Skill**, tick **Claude Code** or **Other agents**. For any other tool, choose **Copy Skill** and paste it into the tool's instructions.
3. Ask your agent: *"Save a sample dashboard to PageDock."*

The page appears in your library, and your agent replies with its link.

### Use the Vault

The Vault is the folder that holds your pages. It is `~/PageDock` at first, and **Settings > AI Tools** shows it and lets you change it.

- Save an HTML file there, and it becomes a page. Subfolders become categories and folders.
- Edit a file there, and its page shows the change. **Show in Finder** on a page takes you to its file.
- Rename or move a file in Finder, and it stays the same page.
- Delete a file, and PageDock keeps the page and offers to put it back.

Folders you serve in place stay where they are and aren't copied to the Vault.

### Import existing pages

In **Settings > AI Tools**, next to **Import**, choose where to look:

| Choose | To bring in |
| --- | --- |
| **Claude app** | Artifacts you have opened in the Claude desktop app on this Mac |
| **Claude Code…** | Pages on this Mac, and artifacts in your Claude account |
| **Copy Prompt** | The same as Claude Code, with another agent |

You see a list first and choose what to copy. The originals stay where they are.

### Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| <kbd>⌘</kbd><kbd>K</kbd> | Find a page |
| <kbd>⌘</kbd><kbd>N</kbd> | Add files |
| <kbd>⇧</kbd><kbd>⌘</kbd><kbd>V</kbd> | New page from the clipboard |
| <kbd>⌘</kbd><kbd>O</kbd> | Open the page in your browser |
| <kbd>⇧</kbd><kbd>⌘</kbd><kbd>C</kbd> | Copy the page's link |
| <kbd>⌥</kbd><kbd>⌘</kbd><kbd>C</kbd> | Copy the page for an agent |
| <kbd>⇧</kbd><kbd>⌘</kbd><kbd>M</kbd> | Move the page to a category or folder |
| <kbd>1</kbd> to <kbd>9</kbd> | Move the page to that category, in the list |
| <kbd>⌘</kbd><kbd>,</kbd> | Open Settings |

## Good to know

- Pages that load live data from the web still need internet for that data.
- Turning on sharing lets anyone on the same Wi-Fi open all the pages PageDock hosts.
- Pages stay available when you close the window. Use the menu bar icon to quit PageDock.
- Deleted pages go to the Trash.
- If the interface looks small, choose **Comfortable** in **Settings > General**.

## Contributing

Found a bug or have an idea? [Open an issue](https://github.com/t1anz0ng/pagedock/issues). To build PageDock yourself, see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

PageDock is open source under the [MIT License](LICENSE). It also includes [third-party software](docs/third-party.md) under its own licenses.
