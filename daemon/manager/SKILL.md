---
name: pagedock
description: Make or update a page that someone will look at in a browser, and save it to PageDock, the page library on this Mac, which gives it a local link. Use this for an artifact, a canvas, an interactive page or explainer, a visualization, a dashboard, a report, slides or a prototype as HTML, a small game or browser tool, or a React component to look at, whenever the user names no other place for it, even if they don't mention PageDock. Also use it to save, host, show or change a page in PageDock or its Vault. Don't use it to edit the source code of a website or app, for files that belong in a project or at a path the user gave, to publish on the internet or on claude.ai, for Markdown, Word, PowerPoint, PDF or image files, or for an answer that fits in the chat.
---

# Save pages to PageDock

PageDock keeps and hosts HTML pages on this Mac. Write a file into its Vault folder and send one HTTP request.
The page then appears in the app and gets a local link that works without internet.

What people call an artifact or a canvas is one HTML page here. Formats that only open in the tool that made them,
such as Cursor's `.canvas.tsx`, don't work in PageDock. Make an HTML page with the same content instead.

## 1. Read the settings

```sh
cat ~/.pagedock/config.json
```

- `dropDir`: the Vault, the folder to write into
- `notifyUrl`: the address to call when you are done

Read this file each time, because both can change. If it is missing, PageDock isn't set up on this Mac. Save the page
in the current folder and say so.

The Vault and the address are outside your project. If a sandbox blocks them, ask for permission.

## 2. Find the page, or a place for a new one

**To change a page that exists**, edit its file and keep the path. A second file would become a second page, and
the link the user has would still show the old one. PageDock keeps the earlier versions.

- Use the `file` from the last answer, or search the Vault for words from the page, such as its title:
  `grep -rlF --include='*.htm*' --exclude-dir=.pagedock "Quarterly sales" "<dropDir>"`
- If `source.tsx` or `source.jsx` is next to `index.html`, PageDock makes the page from that code. Edit the code, not `index.html`.
- If you can't find it or can't tell which page is meant, ask. **Copy for Agent** in PageDock copies a page's link and file.

**For a new page**, run `ls` on the Vault and reuse a category and folder that fit:

```
<dropDir>/<Category>/<Folder>/<page-name>.html          one file
<dropDir>/<Category>/<Folder>/<page-name>/index.html    a page with its own files
```

Missing folders become new categories and folders. A page directly in the Vault goes to the Inbox, which is right when no
category is clear. Choose a name that isn't taken, so that you don't replace another page.

## 3. Write the page

Start `<head>` with these, so that the page can be found and tracked:

```html
<title>Quarterly sales dashboard</title>
<meta name="pagedock:source" content="claude">
<meta name="pagedock:tags" content="sales, dashboard">
```

`source` is the AI or tool that made the page, for example `claude`, `chatgpt`, `gemini` or `cursor`.

- **It has to work offline.** Put styles, scripts, images and data in the file or next to it. PageDock saves
  files that the page loads from public CDNs, but not what its scripts fetch while it runs.
- **It has to be a finished page.** There is no build step and no server. PageDock doesn't show a `.jsx`, `.tsx`, `.svg` or
  `.md` file on its own, so put an SVG inside an HTML page and turn Markdown into HTML.
- **React:** build the component into one HTML file, or a folder with `index.html` and relative paths. Without a build,
  load React, ReactDOM and Babel from a CDN with `<script src>` and put the component in `<script type="text/babel">`.
- **No secrets.** Leave out passwords, API keys and tokens.

## 4. Tell PageDock

```sh
curl -sS -m 60 -X POST "<notifyUrl>" -H 'Content-Type: application/json' -d '{"path":"<absolute path you wrote>"}'
```

```json
{"ok":true,"pages":[{"name":"Quarterly sales dashboard","link":"http://localhost:8080/p/abc123","version":1,"file":"...","online":[],"missingFiles":[]}],"problems":{}}
```

- Give the user the `link` of your page. It keeps working when the page is renamed or moved. Other pages that changed
  can be in the answer too.
- `file` is where the page is now. It differs from your path if the user moved the page or renamed a folder. Use it from then on.
- `online` lists what the page still needs the internet for, and `missingFiles` lists files of its own that aren't there.
  Fix both if you can, or tell the user.
- If `problems` names your file, fix what it says and send the request again. Leave other files alone.

If the request can't connect, PageDock isn't running. The page is safe and appears the next time PageDock opens.
Tell the user that instead of trying again.
