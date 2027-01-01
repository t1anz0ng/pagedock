# PageDock interface specification

PageDock is a macOS library for HTML pages. A page has a source, a place in the library, a file to edit and an address to open. Keep these distinct. A local address does not guarantee that the page can work offline.

## Design decisions

- Let people scan by title, thumbnail and time, then read the actual page. Keep app controls outside the document. Preserve the document’s colors, typography and scroll position.
- Keep navigation stable while the library changes. New arrivals must never steal focus, change the selected page or overwrite typing. Show the smallest action that resolves a problem where it occurs.
- Use color sparingly. Reserve blue for actions, selection and focus. Give every state a label, symbol or shape. Pair dense metrics with simple, quiet navigation.
- Keep controls local to their task. Expand import within its parent, expose hosting details on demand and keep the healthy server to one line.
- Default to English, Compact and access from this Mac only. Respect system appearance and accessibility preferences independently of interface size.

## Foundations

All dimensions are logical points at 1×. Values separated by slashes follow the order of the row label. Dimensions are width × height. Use the screen-specific rules below over generic component defaults. A minimum height can grow for accessibility or translations.

### Color

Use sRGB. Eight digits mean `#RRGGBBAA`. Composite translucent colors over the actual surface.

| Role | Light | Dark |
|---|---|---|
| Primary text and icons | #20252D | #F1F3F7 |
| Secondary text | #616B79 | #B0B7C3 |
| Sidebar counts | #515E70 | #BEC9DB |
| Action, focus | #1666DC | #80B8FF |
| Primary button / hover | #1767DE / #1056B7 | #1767DE / #1056B7 |
| Primary button text | #FFFFFF | #FFFFFF |
| Page selection | #E4EFFF | #293F61 |
| Sidebar selection fill / text | #FFFFFF99 / #0C5DDD | #3374CB59 / #C0DCFF |
| Quick selection fill / text | #1868DD / #FFFFFF | #1868DD / #FFFFFF |
| List, paper surround inside content cards | #FFFFFF | #24252A |
| Window canvas | #F5F6F9 | #1C1D21 |
| Separator and outline | #182C4718 | #E7EDFF1D |
| Hover and field well | #172E500B | #ECF2FF10 |
| Success | #16824D | #51DE93 |
| Warning or failure | #B6431B | #FFAD7E |
| Favorite | #EA9B0D | #FFC252 |
| Sidebar tint | #EFF5FFCE | #242C3DDE |
| Glass control / rim | #FFFFFFBB / #FFFFFFDB | #383A40E8 / #FFFFFF18 |
| Floating surface | #F9FBFFF2 | #2D3038F7 |
| Control shadow | #223D641E | #00000033 |

Status dots use #21B565 running, #818993 stopped and #F47732 failed. The notch uses #060607 with #FAFBFD text, #B2B6C2 detail and #FFB16A warning. QR modules use #151B25 on opaque white in both appearances.

### Materials and spacing

Use translucent material for the sidebar, active capsules, floating controls, sheets, quick open, menus and toasts. Keep the list, preview canvas, web content, thumbnails, QR field, import results and notch solid. Never sample the web page into an overlay that changes its legibility. Use 32 pt blur with 130% saturation on glass controls and 42 pt blur on the sidebar where available. Preserve the fill, 1 pt bright rim, 1 pt outer hairline and short shadow (0, 2, blur 5) without blur. Floating panels use shadows (0, 18, 60, #0C24453D) and (0, 3, 11, #182C451A). Use a #141F341A scrim for sheets and #101E393B for quick open. Anchored menus need no scrim.

Use a 4 pt spacing rhythm, 1 pt dividers and optical adjustments in the tables. Use continuous corners. A capsule radius is half its actual height. Icons use SF Symbols or equivalent outline vectors with approximately 1.5 pt strokes. Use filled symbols for an active favorite or category, a check for completion and a horizontal bar for partial selection. A category can have an emoji in place of its symbol. It keeps its own colors, and in a tile it sits on a pale fill of the category color.

### Type and density

Use the system UI font (SF Pro Text, PingFang SC for Chinese, then system fallback). Use regular 400 for descriptions, medium 500 for controls and navigation, semibold 600 for titles, selected navigation and emphasis. Use tabular figures for counts, timestamps, addresses where practical and changing metrics. Default line height is about 1.45×, with tighter headings. Never scale a web document with the chrome.

| Type role | Compact | Comfortable |
|---|---:|---:|
| Body / sidebar, including children | 13 | 14 |
| Brand / list title | 18 / 19 | 21 / 23 |
| Page title / panel heading | 20 / 16 | 24 / 18 |
| Page row title / detail, counts | 13 / 11 | 15 / 12 |
| Control, tab, search entry / quick input | 12 / 18 | 13 / 21 |
| Badge / keyboard hint / filing hint | 10 / 12 / 11 | 10 / 12 / 11 |
| Server label / row state / popover state | 12 / 11 / 14 | 12 / 12 / 14 |
| Connection row / import result / result detail | 12 / 12 / 11 | 13 / 13 / 11 |
| Notice / menu page title / menu detail | 13 / 12 / 11 | 13 / 12 / 11 |
| Activity value / metric label / status / event text | 20 / 12 / 12 / 12 | 24 / 13 / 13 / 13 |
| Notch collapsed / expanded title | 12 / 12 | 13 / 15 |

Use one persisted `displaySize` setting for Settings › Interface size and View. Map Compact to small native controls and Comfortable to regular. Apply immediately in every window. Keep selection, focused input, device, Preview or Info and scroll anchor.

| Layout and control metrics | Compact | Comfortable |
|---|---:|---:|
| Sidebar / collection width | 196 / 296 | 224 / 344 |
| Sidebar / collection width range | 160–320 / 240–480 | 184–366 / 280–560 |
| Collapsed sidebar width / icon target width | 64 / 40 | 64 / 44 |
| Title bar / detail heading height | 52 / 72 | 64 / 90 |
| Sidebar / collection / preview horizontal inset | 10 / 9 / 16 | 13 / 12 / 21 |
| Detail heading horizontal inset / bottom | 21 / 6 | 28 / 7 |
| Sidebar parent / child row height | 30 / 27 | 32 / 28 |
| Row leading / first child leading / trailing | 19 / 39 / 10 | 19 / 43 / 12 |
| Sidebar icon gap / selection radius | 8 / 8 | 9 / 10 |
| Page row height / radius | 64 / 10 | 80 / 12 |
| Page row horizontal / vertical padding | 10 / 10 | 12 / 13 |
| Thumbnail / radius | 58 × 42 / 7 | 73 × 52 / 8 |
| Image to text / title to detail gap | 10 / 3 | 10 / 5 |
| Search entry height / horizontal padding | 29 / 11 | 34 / 11 |
| Quick open width / input height / footer height | 540 / 59 / 48 | 608 / 72 / 48 |
| Quick result height / thumbnail | 56 / 46 × 34 | 66 / 58 × 42 |
| Menu width / padding / command height | 332 / 17 / 30 | 332 / 17 / 34 |
| Menu page row height / thumbnail | 49 / 40 × 30 | 57 / 40 × 30 |
| Server row height / status dot | 26 / 7 | 29 / 7 |
| Server panel width / horizontal / vertical padding | 234 / 16 / 14 | 234 / 16 / 14 |
| Secondary / primary / toolbar icon button height | 28 / 28 / 28 | 32 / 34 / 32 |
| Capsule horizontal padding / toolbar gap | 11 / 5 | 14 / 7 |
| Main / small icon | 16 / 14 | 18 / 16 |
| Segment height / horizontal inset / track padding | 23 / 10 / 2 | 28 / 11 / 3 |
| Switch / knob diameter | 33 × 19 / 15 | 38 × 22 / 18 |
| Settings title row / title size / side inset | 52 / 20 / 24 | 64 / 24 / 24 |
| Settings column gap / space between blocks / before a second group | 16 / 10 / 16 | 16 / 10 / 16 |
| Settings group title size / gap below / row height, AI Tools row height | 12 / 6 / 39, 39 | 13 / 6 / 47, 42 |
| Settings group padding horizontal, vertical / radius | 4, 3 / 13 | 4, 3 / 16 |
| First launch width / padding / collapsed height | 470 / 16 / ≈225 | 470 / 16 / ≈243 |
| Connection row height / inset / gap | 39 / 10 / 9 | 42 / 10 / 9 |
| Symbol tile / row button height / copy target | 18 / 24 / 24 | 18 / 24 / 24 |
| Import inset / progress bar height | 10 / 5 | 10 / 5 |
| Page or design row / board row / board indent | 42 / 32 / 34 | 46 / 35 / 34 |
| Results maximum, closed groups / open group | 210 / 180 | 230 / 197 |
| Info grid horizontal / vertical inset / gutter | 26 / 24 / 32 | 26 / 24 / 32 |
| Info minimum row / version row / notes field | 30 / 57 / 58 | 32 / 57 / 58 |
| Activity line / figures group height | 34 / 106 | 34 / 112 |
| Figures group horizontal padding / columns | 14 / four equal | 14 / four equal |
| Sparkline width (approximate) × height | 126 × 32 | 126 × 32 |
| Event heading row / event row / preferred list height with heading | 30 / 40 / 218 | 30 / 46 / 218 |
| Event horizontal inset / column gap / group radius | 14 / 8 / 11 | 14 / 8 / 11 |
| Time / Type / Source / Details / Result width | 76 / 72 / 100 / flexible / 76 | 76 / 72 / 100 / flexible / 76 |
| Notice padding horizontal, vertical | 14, 9 | 14, 9 |
| Toast padding horizontal / vertical / gap | 14 / 11 / 13 | 17 / 14 / 13 |
| Notch collapsed / expanded header height | 44 / 56 | 50 / 64 |
| Expanded notch width / horizontal inset | 352 / 16 | 352 / 16 |
| Preview / generic floating panel / window radius | 13 / 18 / 24 | 16 / 22 / 24 |
| Server / setup and settings / toast radius | 16 / 17 / 18 | 16 / 17 / 18 |
| Connection group / results / notice / badge radius | 11 / 9 / 12 / 5 | 11 / 9 / 12 / 5 |

## Component contract

Use both sizes above unless a fixed dimension is stated. Use intrinsic widths for labels. The interaction states are Default, Hover, Selected, Disabled and Focus where applicable. Hover adds the hover well, pressed darkens the action, selection persists after pointer exit, disabled suppresses activation, and keyboard focus adds an independent 2 pt ring. Only selectable items expose selection. Static text, badges and status indicators have no hover or focus of their own.

| Component | Variants, states and use |
|---|---|
| SidebarItem | Library destination, smart list or tool. Leading icon, title and optional trailing count. Selected uses the sidebar tint and semibold label. |
| FolderItem | Parent or child. Disclosure rotates on expansion. Add 14 pt per deeper level. A valid drop target gets a blue outline separate from selection. |
| PageRow | Unique thumbnail, title, badge, folder and time, optional trailing star. Selected uses the page selection fill. Preserve the title when metadata must shorten. |
| Badge | New, Updated, Incomplete, Missing, Off, Current or In PageDock. Fit text with 5 horizontal and 2 vertical padding. Use warning for missing content, success for current or imported. |
| Button | Primary for the default action, secondary glass for alternatives, icon for common toolbar actions, text for local fixes. Allow one default per active task. |
| AgentAction | Wand and stars beside the two-sheet Copy Link icon. Toolbar, menu and copied feedback. Use a 16-radius temporary pill with check and 14 × 9 padding. |
| SearchField | Quiet Search pages entry opens the focused query field. Support empty, typing, selected result and no match. |
| QuickResult / SearchMatch | Page thumbnail, text excerpt, folder or tool glyph. Use solid blue and white for the keyboard selection. A text hit shows its matching sentence. |
| SegmentedControl | Mutually exclusive Preview / Info, device, interface size or activity filter. Raise only the selected segment. Keep 2 pt between options. |
| Switch | On or Off, focusable or disabled. Move the white knob between ends with a 2 pt inset. Label the setting, not the switch position. |
| SettingsRow | Label plus switch, choice, value or action. Add 8 pt vertical padding for helper text. Use a divider within groups. |
| EntryField | Single-line name, port or tags, multiline notes, icon or color choice, file path or clipboard source. Use 7-radius wells with 9 × 6 padding for editable text. Validate before committing. |
| SetupRow | Vault, Skill or Import. Colored symbol tile, label, flexible space and trailing controls. Support update available, copied and expanded states. |
| ImportPanel | Inline region below the Import controls. Hidden, waiting, scanning, choosing, empty, importing, failed or complete. Keep status and actions outside its scroll view. |
| ArtifactRow | Single page, design parent or indented board. Checked, unchecked, mixed parent, unavailable, incomplete, already imported or busy. Separate disclosure from selection. |
| ImportProgress | Determinate scan or import with text counts. Show waiting text until totals are known. A 5 pt track spans the available width. |
| ImportSummary | Inline result after explicit import. For background arrivals use a dismissible list summary with 13 pt padding and 10 radius. |
| FilingBar | Inbox keyboard hints and Move to… at list foot. Wrap with 9 pt gaps and 12 pt padding. |
| DropTarget | Window or named folder. Use 2 pt dashed accent border, radius 20. Standard overlay height 230, named folder 126. Never intercept the drop. |
| Notice | Missing files, dependency, offline success or deferred refresh. One leading symbol, explanation and optional action. Allow wrapping before hiding a fix. |
| VersionRow | Version, date and tool with Current or Restore. Only earlier versions have a restore action. |
| CommandMenu / CommandRow | Add, grouping, Page and context actions. Use native menus with trailing shortcuts and checks. Custom equivalent width 254, padding 8, radius 14. |
| ServerStatus | Running, Stopped or Failed. One line with dot, Server, state and chevron. Entire row opens controls. |
| EventRow | Time, Type, Source, Details, Result. Agent, File, Request or Server. Keep timestamps aligned and results legible without color. |
| MenuRow / MenuAction | Recent page with separate copy target, or full-width command with icon and optional shortcut. Keyboard focus and hover cover the active target only. |
| Toast | One page, batch or error. Use a 54 × 42 thumbnail or warning, two lines, action and close. |
| Notch | Idle, arrival, expanded single or batch, server problem. Use opaque black, 4 pt top and 23 pt bottom radii. No idle hit area. |


## Library and navigation

Use a resizable unified window, initially 1280 × 820 with a minimum of 980 × 600. At 1352 × 810, the sidebar and collection take their token widths, leaving the detail pane flexible. Keep the traffic lights and sidebar toggle at the leading edge. The sidebar is either full or collapsed to a strip of icons, and hides only while reading. Preserve this preference across launches. Let the middle and detail panes scroll independently. People drag the trailing edge of the sidebar and of the collection to change their widths, with the resize pointer over 9 pt around the line, and double-click it for the normal width. Keep the choice in proportion across interface sizes and launches. The page keeps at least 400 pt, or 440 in Comfortable: an edge stops there, and in a narrower window the collection gives way first, then the sidebar. The strip has a fixed width.

While no page is open, as after every launch, the collection takes the whole width and there is no detail pane. Its pages are then cards: a large picture, 1.56 to 1, with title, badge, place and time below, as many side by side as fit at 216 pt or more, 256 in Comfortable. Groups and their headers stay. Opening a page slides the pane in from the right while the cards move into the rows of the narrow collection, and the page stays in view. Cards do all that rows do. An arrow key opens the first or last page. Close Page at the end of the toolbar, or Escape in the list, slides it out again.

**Sidebar.** Start with All pages, Inbox, Recent and Favorites, right below the title bar row. The app’s icon and name aren’t shown. Show Needs internet when applicable. Show Categories with an add button, collapsible nested folders, then **Made with** with one row per identified AI tool. Counts follow the current library, including descendants for parent categories. Hide zero counts. Under the pointer, a category or folder shows a pencil in place of its count, which opens the editor beside the row. The pencil stays in the accessibility tree without the pointer. Pin Server and Settings to the bottom and scroll the destinations if necessary. Show the current selection even when keyboard focus is in the preview.

**Collapsed sidebar.** Keep a strip of icons only as wide as the traffic lights, which are centered over the icons with the sidebar button below them. For the strip, move the lights to 7 pt from the edge and 18 pt apart. Elsewhere they are at 18 and 20. Keep the order, selection, context menus and drop targets of All pages, Inbox, Recent, Favorites, Needs internet, the categories and the tools, and Server and Settings at the bottom. Short lines replace the headings, and the add button follows the categories. Nested folders have no icon: their category is selected for them and lists them under Folders in its context menu. The strip has no room for the pencil, so edit from the collection title. Show name and count in a tooltip beside the icon, also while something is dragged over it. Server shows a dot while it runs, a ring when stopped and a warning triangle after a failure.

**Collection.** Put Search pages with ⌘K above the destination title, count and Group pages menu. For a category or folder, a pencil that is always visible stands before that menu and opens its editor below. Default to Date with newest first and Today, Yesterday or a localized date as headers. Category groups by location. Persist this choice. A row shows its own thumbnail and meaningful secondary context without repeating the group header. Single click selects, double click reads. Preserve selection by identity through updates. If a move removes the selected page, select an adjacent page or clear the detail.

**Empty states.** An empty library keeps the sidebar and search, with one centered region replacing collection and detail. Use a small fan of example thumbnails, the app icon, “No pages yet” and “Save an HTML file in this folder to add it to your library. You can also ask your agent to save it here.” Show the configured folder as a copyable capsule, “Watching for changes” when active, Paste Code and primary Connect AI tools…. For an empty destination use “No pages here yet”. Do not invite setup again.

**Arrivals.** A local notification refreshes immediately. File observation also picks up changes. Coalesce repeated sightings of a revision. Mark additions New and later revisions Updated until opened. Keep a reading user in place. Show “{n} pages came in” above the collection for a batch, with a dismiss button. Use “Ready in your library.” or “{n} needs internet.” with Show targeting Needs internet. Inflect counts correctly. An explicit Claude import reports inside its own row instead of duplicating this banner.

**Inbox.** Show unfiled pages and count. Display the first nine categories in sidebar order with their numeric shortcuts at the bottom, followed by M and Move to…. The same list-focused shortcuts work elsewhere. Move to… opens a 410-wide picker titled Move “{title}” to… with “Find a folder or category”. Offer Inbox, categories and nested folders, filter as typed and identify parents for duplicate names. Return files the selection. Escape cancels. Confirm “Moved to {destination}” with Undo, wherever the move was made. Holding a number key files one page. Do not consume number keys in page content or text fields.

### Quick open

The collection field, Quick Open and Find Pages… share a single palette near the top center. Focus the input “Search pages, folders, or tools”. With no query, show recent entries. Match names, paths, tags and notes first under Pages. Add distinct full-text matches under Found in the text with a contextual excerpt. Under Go to, list categories, folders and tools with their parent or Made with. The result area scrolls at 382 pt. Keep input and keyboard hints visible. The library behind it leaves the accessibility tree, but a notice above it stays. The input takes the cursor even while another app is in front.

Select the first result, keep the highlighted row in view with ↑ and ↓, and support pointer selection. Return locates a page in Preview or navigates to its destination. If the page lies outside the current filter, reveal it in All pages. Copy shortcuts target the highlighted page and leave the query intact. With an empty library and no query show “No pages yet”. With no match show “No results. Try a different word.” Disable result actions. Escape dismisses and returns focus to the opener.

### Adding, organizing and deleting

| Entry | Behavior and wording |
|---|---|
| Add Files… | Allow multiple HTML or React (JSX, TSX) files, folders or ZIP archives. Use the selected destination where valid, otherwise Inbox. |
| Drag to window / folder | Say “Drop HTML files, folders or ZIP archives here” or “… into {folder}”. Highlight the actual destination. Remove feedback on exit, drop or cancel. |
| Paste Code | Prefer clipboard file URLs, then HTML or React source, then HTML clipboard data. Empty or invalid input says “There is no page on the clipboard. Copy its HTML or React code first, then try again.” with OK. When code can’t become a page, say why in one sentence and what to ask the AI for in the next. |
| New Category… | Open “New category” with Name, Icon and Color. Use a row of symbol options and checked swatches. Save commits a valid unique name. |
| New Folder… / Rename… | Use “New folder” or “Rename page”. Prefill the current name for rename. Validate in context. “Enter a unique name without special characters” is the correction for invalid names. |
| Category or folder menu | Support creation below a parent, rename and delete. Categories also offer color, icon with the common emoji in a submenu, Move Up and Move Down. Disable impossible moves. |
| Category or folder editor | A 234-wide popover from the pencil, padding 16, with everything the menu offers as plain controls. Name comes first, with its text selected. A category has checked color swatches, an icon list and Move Up and Move Down. The list is 190 high with seven to a row, the symbols first and then every emoji, the common ones in front. Its search takes names or a typed emoji. A folder has the list of categories it can move to. New Folder…, Delete… and Done end it. Changes apply at once and keep it open. The name is saved when it closes, except with Escape. |
| Serve Folder in Place… | “Choose a folder to serve in place”. Show the chosen location and “Files stay in this folder. PageDock won’t keep versions.” Offer Cancel and Serve in place. Track changes at the source. |
| Delete… | Ask Delete “{title}”? For managed pages say “All versions and the file in the Vault go to the Trash.” For linked pages say “The original folder stays where it is.” Offer Cancel and destructive Delete. |

Use 410-wide custom name and confirmation panels with 22 pt padding in Compact. Native file choosers retain system dimensions. Keep errors next to the action and preserve valid input on failure.

## Preview, reading and page information

**Preview.** At leading edge, Preview and Info switch the full detail area. At trailing edge, order favorite, Copy Link, Copy for Agent, Open on phone, Open in browser, Read and Close Page. Use the star, two sheets, wand and stars, QR grid, outbound arrow, diagonal expansion and cross symbols. Collapse the browser label to its icon before dropping any action. Put title and selectable local URL below the toolbar, opposite Desktop, Tablet and Phone. Desktop fills available width. Center Tablet at 768 pt capped at available width minus 42, and Phone at 390 pt capped to fit. Reflow the web view at the chosen width. Preserve its actual interaction and color scheme.

**Reading.** Hide both left panes, the detail heading and device picker. Keep a slim bar with Library, centered title and the common actions through Open in browser. Leave 10 pt around the document sides and bottom. Escape or Library restores the prior destination, selected page, device and scroll anchors.

**Copy and menus.** Copy Link copies the page URL alone and confirms “Local link copied”. Copy for Agent copies plain text containing the title, local link, “File: {editable path}” and “Save your edits to this path to update the page in PageDock.” Ask the control plane for the actual editable file, creating a drop-folder copy when required. Show “Copied for agent” with a check only after success. Surface a failure instead of copying a guessed path. Never include the edit path in ordinary link sharing. Where the window may be closed, in the menu bar and below the notch, the button itself shows a check.

Keep the two copy actions adjacent in both toolbars, the Page menu and the page’s context menu. The menu targets the clicked page. Page also includes Open in Browser, Read or Back to Library, Reload Preview, Move to…, Rename…, Add New Version… and Delete…. The context menu also offers Show in Finder, Add to Favorites or Remove from Favorites and Stop Hosting or Host. Disable unavailable commands. Menu bar recent rows keep just Copy Link. Arrival notices prioritize opening the page and never expose a file path.

**Info.** Use a scrollable surface with a 1.2:1 column split. Stack at narrow widths. Details includes Folder, Made with, From, Last updated, Added, Opened in a browser, File, Size, Offline and Local link. Link Folder to the move picker. Make the source editable with Not Set and known tools. Reveal File in Finder: the page’s file in the Vault or its linked folder, never the library’s own copy, where an edit would be lost. Without one, show “Not in the Vault” and disable Show in Finder. Let users copy Local link. Show only meaningful metadata. Edit comma-separated Tags and multiline Notes below. Preserve drafts on refresh.

Hosting includes Host this page, Single-page app and List folder contents. Explain fallback routing and directory indexing before enabling them. Stopping one page leaves the server and other pages alone. Versions shows newest first with version, timestamp, origin, Current or Restore, followed by Add new version…. Restore switches the active revision and refreshes the preview. For linked folders replace history and version actions with “This page is served from its own folder, so PageDock doesn’t keep versions of it.”

| State | What the user sees and can do |
|---|---|
| Incomplete | Incomplete badge and an amber notice above the document. “{n} files are missing. Import it with an agent to get everything.” Show Import… for a recoverable Claude source. Keep available content readable. |
| External dependencies | “Needs internet: {n} web files”. List the dependencies in help. Offer Save for offline when files can be saved locally. Show progress during saving. Do not rewrite linked folders. |
| Saved | “Works without internet” in green with a check. Remove from Needs internet. Never claim success while required resources remain remote. |
| Partial save | “Couldn’t save all files” and a specific reason, for example “This page still needs internet for a live data feed.” Keep the online state after OK. |
| Hosting disabled | Off badge. Replace preview with “This page is off”, “PageDock isn’t hosting it.” and Host this page. |
| Not in the Vault | “Its file was deleted from the Vault.” above the document, with Put Back and Delete…. The page keeps working. |
| Vault filled | Once after an upgrade, one line above the page list: “Pages are in the Vault”, Show and dismiss. Show opens the folder. |
| Missing root | Missing badge and “Files are missing” with the expected path. Retain metadata. Do not show a stale live preview. |
| Update while typing | “A new version is ready. Your typing was left alone.” Keep focus, caret and live document. Show it applies the pending revision. Otherwise update automatically. |

## Settings and connection

Settings is a destination in the main window, in the same style as the library. It is one page without tabs. The row at the bottom of the sidebar opens it and takes the selected look, and no library row stays selected. Settings replaces the collection and the preview. ⌘, opens the main window if it is closed and goes to Settings.

Put **Settings** at the leading edge of the title bar row. Below it, show white groups on the window canvas in two equal columns, each with its title above. Activity follows at full width.

| Place | Groups and rows, in order |
|---|---|
| Left column | AI Tools: Vault, Skill, Import. Notifications: Show alerts below the notch, New pages, Server error, then its note. |
| Right column | General: Interface size, Open at login. Hosting and pages: Port, Share on local network, Save web files for offline use, Versions kept for each page, Library. |
| Full width | Activity: one line with state and filter, the four figures, the events. |

Use one column when the content area is narrower than 900 pt in Compact or 1010 in Comfortable, so that the three Import buttons fit, in the order AI Tools, General, Hosting and pages, Notifications, Activity. This applies at the minimum window width with the sidebar full or collapsed. The page scrolls as a whole when it does not fit. Never stretch rows to fill height. Extra height goes to the event list, which keeps at least four rows.

With the sidebar collapsed, show Done at the trailing edge of the title bar row. Escape or Done returns to the previous destination with its selected page, reading mode and scroll position, unless a field or the expanded import uses Escape first. Keep the page’s scroll position for the session.

First launch is the one place that stays a sheet. It uses the same three AI Tools rows under **Connect your AI tools**, with Done in the lower trailing corner.

| Group | Controls |
|---|---|
| General | Interface size with Compact and Comfortable. Open at login reflects system registration and reverts on failure. |
| Hosting and pages | Port defaults to 8080. Commit a valid port on Return. Explain conflicts and retain the last working value on failure. Share on local network defaults off. Save web files for offline use defaults on. Versions kept for each page offers Latest 5, Latest 20 (default), Latest 50, Latest 100 and All. Library offers Show in Finder for the managed data directory, normally `~/Library/Application Support/PageDock`. Give Share on local network and Save web files a tooltip and accessibility hint: “Devices on the same Wi-Fi can open all hosted pages.” and “Keep scripts, styles, fonts and images with new pages.” While sharing is on, also show its sentence as a second line in the row. |
| Notifications | Show alerts below the notch defaults off. “On other displays, alerts appear under the menu bar.” New pages and Server error default on independently. |

### AI Tools

Keep exactly three single-line rows. Use an 18 pt blue folder, purple wand and orange inbox tile, respectively. Allow intrinsic widths for buttons and checkboxes. Shorten a long folder path in the middle and expose its full value on hover and to assistive technology.

| Row | Controls and behavior |
|---|---|
| Vault | Show the watched location, initially `~/PageDock`. Change… opens a directory chooser. Cancel preserves the previous location. Choosing copies the files and leaves the old folder. If pages can’t be put there, show an amber triangle with the reason in help, and Retry. If the folder is gone, show the triangle alone, or with Create Again when its parent folder is there. Never create it unasked, because its disk may be away. |
| Skill | Claude Code and Other agents checkboxes reflect installed targets. Offer Update when installed instructions are from another version. Never offer it for a copy that the person edited; its tooltip says so. Copy Skill copies the instructions for another tool. |
| Import | Claude app… toggles the inline list. Claude Code… opens “Import with Claude Code” with Cancel and Open Claude Code. “Finds pages on this Mac and all artifacts in your Claude account. Press Return in Claude Code to start.” Copy Prompt copies the migration request for another agent. |

For Copy Prompt use help text “Ask an agent to copy existing pages into PageDock.” The prompt requests a reviewable list of local static pages and account artifacts, copies only approved items with their assets and preserves originals. On successful copy replace the icon with a check and show Copied briefly, without widening the row.

### Inline Claude import

Expand under the Import controls in the same rounded group. Keep the parent’s top edge and width fixed, allowing the lower edge to grow. In Settings, this pushes down Notifications and Activity and leaves the right column in place. Keep the first two rows, import controls, status, actions and first-launch footer visible. Only results scroll. Use the lesser of the density cap and remaining visible screen height after subtracting fixed chrome, margins and safe areas. Recompute on resize, disclosure and display change. Never present a second import window.

| State | Content and interaction |
|---|---|
| Waiting for access | “Looking through Claude’s files…” If no progress after five seconds, show “macOS may be asking for access to Claude’s files. Look for its window and choose Allow.” Allow Cancel. |
| Looking | Increment “Checked {checked} of {total} files”, fill progress and append results as discovered. Preserve order and scroll. Import and selection are disabled until the scan completes. |
| Choosing | “Artifacts opened on this Mac”. Show readable results, dates or availability notes, and “{n} more couldn’t be read.” when needed. Use Cancel and Import {n}. With no selection use disabled Import. |
| Nothing found | “Nothing here yet. Open an artifact in the Claude desktop app, then try again.” Offer Cancel and Try again. |
| Importing | “Importing {current} of {total}”, progress and disabled Importing…. Freeze selection, source controls and Done. Keep Cancel and the Claude app… disclosure active. Show “Cancel keeps the pages that are finished.” above the list. |
| Error | “The search stopped early. Try again.” or a specific read or write error. Retain usable results. Try again repeats failed work without duplicating successful items. |
| Summary | Replace results with a check, “Import complete” and “Imported {n} pages to Inbox.” Close collapses the region. Re-enable Done. Partial success must show imported and failed counts with a retry path. |

A plain page is one checkbox row. Group by design identity, never by display title. A design has **one parent row** with an independent checkbox, disclosure chevron, title and trailing “{n} boards”, or “{left} of {n} left” when some are in PageDock already. Expanding reveals individually selectable boards. Clicking the title or chevron toggles disclosure without changing selection. Parent selection applies to all eligible children, even when collapsed. Derive unchecked, mixed and checked from none, some or all eligible children. Count selected pages and boards exactly once, never count the parent. Keep a stable identity for each board. Default complete new items on. Disable In PageDock. Leave “Content is on claude.ai, use an agent” and “Some files are missing” unchecked initially.

Reserve space for the checkbox, chevron, count and status before measuring the title. Truncate only the title at the end on a grapheme boundary. Show the full mixed-script title on hover and as its accessible name. Keep board selection across collapse and expansion.

Claude app… again, Cancel or Escape collapses the region. Stop further scanning or queued imports and retain completed work. Return focus to Claude app…. Before copying begins Done may dismiss the sheet and stop scanning. During copying prevent accidental dismissal. Completion stays visible in place until acknowledged. In Settings, a scan or import continues when the person goes to another destination, and its current state is shown on return. Only Cancel, the Claude app… button or Escape in the expanded region stops it.


### Activity

Activity is the last block of the Settings page. Show activity scrolls to it, and it has no shortcut of its own.

Start with one line: **Activity, last hour**, the server dot and text state, This Mac or Local network, address and port, then uptime, and the event filter at the trailing edge. In one column, put the filter on its own line between this line and the figures. Replace uptime with Start when stopped, or a cause and recovery action on failure. For a port conflict use the same checked port suggestion as the server popover. Keep previous measurements and events visible during an outage and after recovery.

In one rounded group show Agent notifications (#327DEE), File events (#21A382), Requests (#8E70CE) and Avg. response (#758AA5). Give each an equal column, a tabular value and a sparkline on the same time axis. Show latency in ms. Append + to a count limited by retained samples. With no samples show zero counts, a dash for unknown latency and flat baselines.

Filter events by All, Agent, File, Request, Server and Errors. Initially select All. Filtering changes only the rows. Preserve the active filter and each filter’s scroll position when leaving Settings. Show newest first and keep the visible event anchored when new rows arrive during review. Align times and right-align results. Keep HTTP codes and failure text visible. Shorten details before results and expose the full text on demand. Keep headings over “No events yet” for an empty log or “No matching events” for an empty filter.

## Local service and network

Keep the library available when the main window closes. Explicit Quit PageDock ends the session. The local server hosts pages. Use the stable local link returned by the service, including its current port. The server can forward to a separate origin for each page. Never substitute a guessed URL.

| Server state | Sidebar and popover | Preview |
|---|---|---|
| Running | Green dot, Running, address, Stop | Live page when enabled |
| Stopped | Gray dot, Stopped, address, Start | “Server stopped” |
| Failed | Orange dot, Failed, address, Retry, cause and fix | “Server failed to start” |
| Control plane unavailable | “PageDock server stopped” and “The local service is not responding.” Offer Cancel or Start again. | Keep library metadata if available. Avoid repeated alerts. |

Anchor the popover above Server. End every server popover with Show activity. Dismiss the popover, open Settings and scroll to Activity with the current filter. Keep the address selectable and available to open or copy. On conflict show “Port {port} is in use.” and “Use port {availablePort}” only after checking availability. Otherwise offer Use another port. Refresh displayed addresses and QR codes after a change. In stopped and failed previews show “Start the server to preview pages. Your files are still on this Mac.” with Show server.

### Open on phone

Use a 395-wide panel with the page title, close control and one of these states. Keep the address selectable and use **12 pt vertical space** between consecutive actions.

| Condition | Content |
|---|---|
| Server stopped | “Start the server to share this page.” and Show server |
| Disabled or missing page | “This page isn’t being hosted.” and Done |
| Network sharing off | “This Mac only” and “Anyone on this network can open every page PageDock hosts. Only share on a network you trust.” Offer Share on local network. |
| Sharing on, no LAN address | “This Mac isn’t on a local network right now.” and “Join the same Wi-Fi network as your phone to share this page.” Offer Done. |
| Reachable | 190 × 190 QR field with quiet zone, exact LAN URL and “Connect your phone to the same network and allow incoming connections on your Mac.” Offer primary Copy address and secondary Turn off network access. |

Encode the LAN URL of this page only. Never encode localhost, a file path or a stale address. Keep a usable address if QR rendering fails. Do not enable sharing just by opening this panel.

### Menu bar

The menu bar icon opens a compact popover. Mark a failure with a dot, not a running badge. Include PageDock, Settings, Server, Recent, up to three page rows with independent Copy Link actions, Open library and Quick open. Opening a row uses the browser. Copying keeps the popover usable. An empty list says “No pages yet”. Retain access to clipboard creation and Quit PageDock when the library window is closed.

## Alerts and toasts

Use one notice at a time. New pages controls additions only. Updates to known pages use the row marker and input protection. Server error controls failure notices. Coalesce arrivals by page ID, keeping the latest last. A new arrival never displaces an expanded alert or a failure. Suppress duplicate failures, dismiss resolved failures and avoid duplicating an already visible error.

| Preference and environment | Destination |
|---|---|
| Notch off, library visible | Lower trailing corner inside the window. Keep clear of the current action. |
| Notch off, library hidden or minimized | Ordinary arrivals are silent. Urgent failures appear below the menu bar. |
| Notch on, usable camera housing | Center below the housing, including when the library is hidden. |
| Notch on, no usable housing | Top trailing toast below the menu bar. Never draw a fake notch. |

Use SwiftUI content in a nonactivating AppKit panel. Calculate the housing from the main screen’s safe area and auxiliary top rectangles. Treat a housing covered by a full-screen window as unavailable. Recalculate on screen, resolution and Space changes. Keep controls out of the cutout and the menu bar. At idle there is no extra surface, focus or event capture. Only an explicitly expanded alert can become key to handle Escape. Restore prior focus after dismissal.

| State | Message and actions |
|---|---|
| Single toast | “Added {title}”, tool and location. Open activates PageDock and reads the page. |
| Batch toast | “Added {n} pages”, comma-separated titles. Open shows All pages and selects the most recent arrival. |
| Compact notch | App icon, “New page · {title}” or “{n} new pages” and disclosure. Click expands without opening the document. |
| Expanded single | 59 × 43 thumbnail, title, tool, folder and relative time. Copy link copies only the URL and closes. Open page enters reading. |
| Expanded batch | Count and titles. Show pages reveals the latest in All pages. Omit the single-page copy action. |
| Confirmation | A check and “Local link copied”, “Address copied”, “Copied for agent” or “Moved to {destination}”, the last with Undo. In the window, after something the person did there, also when alerts are off or below the notch. It sits above another notice. |
| Failure | Toast shows “Server failed to start”, reason and View. Notch shows a warning, “Server error · Port in use” or the actual cause, and a chevron. Either action reveals the main window, leaves reading if necessary and opens the server popover, which has the fix. |

Include Close on toasts and expanded alerts. Start a four-second timer for an unexpanded notice, and one of eight seconds where it has Undo. A confirmation needs no Close. Pause on hover or keyboard focus and restart on exit. Expanded alerts persist until action, Close, Escape or outside click. Announce a new notice once. Make every transient action available through persistent navigation too.

## Keyboard and interface wording

Use sentence case in windows, including “All pages”, “Open in browser” and “Add to favorites”. Use macOS menu capitalization for commands, including “All Pages”, “Open in Browser” and “Add to Favorites”. Preserve **PageDock**, **AI Tools**, **Made with**, **Claude app…**, **Claude Code…**, **Copy Link** and **Copy for Agent** exactly in their named controls. Keep user-supplied titles unchanged. Use “page” for a library item, “artifact” for a Claude source and “board” for a selectable part of a design. A category owns folders. A tool identifies the creator.

Lead with the action or problem. Give one practical next step. Use an ellipsis character when an action needs further input, including the Claude source controls. Use periods for complete sentences and omit them from titles and short confirmations. Replace braces in this specification with live values. Localize dates, quantities and singular forms. Avoid exposing implementation errors without a recovery action.

| Shortcut | Scope and action |
|---|---|
| ⌘1 / ⌘2 / ⌘3 / ⌘4 | All Pages / Inbox / Recent / Favorites |
| ⌃⌘S | Collapse Sidebar or Expand Sidebar |
| ⌘K / ⌘F | Quick Open / Find Pages… |
| ⌘N / ⇧⌘V | Add Files… / New Page from Clipboard |
| ⇧⌘N / ⌥⌘N | New Folder… / New Category… |
| ⌘, | Settings |
| ↑ / ↓, Return | Navigate and confirm in the list or palette. Return on the focused page row reads it. |
| 1–9 / M | Focused list only, file to category / open Move to… |
| ⇧⌘M | Move to… for the active page |
| ⌘O / ⌘R | Open in Browser / Reload Preview |
| ⇧⌘C / ⌥⌘C | Copy Link / Copy for Agent |
| Delete | Delete… with confirmation for the selected page |
| Space / Return | Toggle a focused checkbox or switch / invoke the active default action |
| Escape | Dismiss the innermost disclosure, picker or sheet first. From reading, return to Library. In the list, close the page. |
| ⌘Q | Quit PageDock |

Respect the responder chain. Preserve editing, input method composition, web forms and ordinary text copying. Do not bind a global Return to Done while an import action has focus.

## Motion and accessibility

Use the ease-out curve cubic-bezier(0.2, 0.8, 0.2, 1) unless specified. Animate from the current presentation state when interrupted. With Reduce Motion, set the final layout immediately and crossfade only. Keep timers and interaction outcomes unchanged.

| Trigger | Change | Duration | Curve | Reduce Motion |
|---|---|---:|---|---|
| Select page, destination including Settings, or Preview / Info | Fade in content | 140 ms | Ease-out | 90 ms fade |
| Open quick open, menu or server | Rise 8 pt from 98% with opacity | 160 ms | Ease-out | 90 ms fade |
| Size or device | Reflow, then fade in | 160 ms | Ease-out | 90 ms fade |
| Expand Import | Reveal downward from zero height, parent top fixed | 200 ms | Ease-out | 90 ms fade |
| Collapse Import | Clip height to zero and fade | 160 ms | CSS ease-out (0, 0, 0.58, 1) | 90 ms fade |
| Collapse / expand sidebar | The column changes width, icons and window buttons move with it, and the words fade | 240 ms, words 160 ms | Ease-out | At once |
| Collapse / expand folders, or boards in Import | Rows below move, and the folders or boards fade | 160 ms | Ease-out | 90 ms fade |
| Open / close page | The pane slides in from the right or out, cards turn into rows or back | 240 ms | Ease-out | 90 ms fade |
| Enter / exit reading | Paper from 95.5% and 18 pt offset on entry, 102.5% on exit. Sidebar travels 12 pt. | 240 ms | Ease-out | 90 ms fade |
| Page added | New row settles down 8 pt, preserve scroll anchor | 220 ms | Ease-out | 90 ms fade |
| Toast | Rise 7 pt in window, enter from above at menu bar | 180 ms | Ease-out | 90 ms fade |
| Notch arrival or expansion | Reveal from top center, scale from 86% × 68% | 220 ms | Ease-out | 90 ms fade |
| Alert timeout | Fade away | 140 ms | Linear | 90 ms fade |

- **Reduce Transparency** removes blur. Use opaque canvas for sidebar, opaque list surface for controls, groups, menu bar and panels, and page selection fill for selected navigation. Retain outlines and hierarchy. With Increase Contrast, strengthen separators and focus indicators. Maintain at least 4.5:1 for ordinary text and 3:1 for large text and essential nontext indicators. Darken or lighten semantic ink against its actual composite when needed.
- Expose native roles, names, values, selection, disclosure, mixed check state and disabled reasons. Give icon-only buttons the exact action name and a tooltip with shortcut. It shows about half a second after the pointer rests on the button, and at once on the next one. Add a short second line where the name doesn’t explain the action. Label switches by setting. Hide decorative duplicates, preserve spoken titles and announce scan completion, copy results, errors and batch counts without reading every progress tick.
- Keyboard order follows visual order. Keep focus visible above glass, scroll focused rows into view and restore focus after dismissal. Provide full-row hit targets, keyboard equivalents for drag and hover, and a selectable URL beside the QR code. Never require color, animation or a pointer to interpret state.
- Use intrinsic label widths and allow explanatory text to wrap. Truncate titles only after protecting badges, counts and controls. Test long mixed-language titles, both appearances, both densities, reduced effects, a small laptop display and an external display with no notch.

## Implementation alignment

The design values above govern custom chrome. Preserve native macOS window behavior and system control metrics where indicated. The table identifies actionable differences with the SwiftUI implementation.

| Area | SwiftUI behavior or value | Decision |
|---|---|---|
| Navigation and page rows | Comfortable parent / child 37 / 32, icon gap 11, thumbnail gap 14. Child text 12 / 13. | Use 32 / 28, 9 and 10 in Comfortable and body sizes for children. |
| Materials | Sidebar #EAF2FF or #242C3D at 78% | Use the sidebar tints above with native vibrancy and accessibility behavior. |
| Controls and server | Comfortable segment horizontal padding 12, Server label 11 / 12, popover state 13 and padding 16 throughout. Use another port requests the next available port. | Use 11, 12 / 12, 14 and 16 horizontal by 14 vertical. Add Show activity. Keep Use another port unless availability is known. |
| First launch and AI Tools | Sheet 470 / 530, padding 16 / 20, rows 39 / 47 and a fourth Try it row. | Use three rows at 39 / 42, a 470-wide sheet and 16 inset. |
| Claude import | Separate 430 / 480 sheet with flat items, list capped at 280 and progress counts with spinner. | Expand inline with grouped designs, capped results, progress track, retry and local summary. Use stable design and board IDs. |
| Preview and Info | Notice height 38 / 42. Info inset 24 / 32 and rows 39 / 47. | Use content-height notices and the two-column Info metrics. |
| Quick open and Move to… | Shared picker with 40 / 48 footer, 18 / 22 input inset, 12 / 14 gap and 340 / 390 results cap. | Use 48, 22, 14 and 382 for quick open. Use the 410-wide filing picker and the no-match guidance above. |
| Phone sharing | 250-wide popover, padding 16, 170 code with 8 inset and Copy address. | Use the 395-wide panel, 190 QR field and separated network-off control. |
| Menu bar | Width 300, padding 10, four Latest rows at 49 and direct server action. | Use the wider Recent layout with three rows. Route server changes through the status popover. |
| Alerts | Expanded width 320 / 350 and title 13 / 15. Server failures reveal the library and open the server popover. | Use 352 where the safe area permits and the specified title sizes. Keep opening the server popover. |
