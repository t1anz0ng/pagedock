---
name: pagedock
description: Save an HTML page, artifact, report, prototype or small web app to PageDock, the local page library on this Mac, and get a local link. Use when the user asks to save, publish, host or show a page locally, mentions PageDock, or when you have finished an HTML page that they will want to keep.
---

# Save pages to PageDock

PageDock hosts HTML pages on this Mac. You write a file into its Vault folder and send one
HTTP request. The page then appears in the app and gets a local link.

## 1. Read the settings

```sh
cat ~/.pagedock/config.json
```

- `dropDir`: the Vault, the folder to write into
- `notifyUrl`: the address to call when you are done
- `baseUrl`: where the whole library can be browsed

Read this file each time, because the user can change these. If it is missing, PageDock
isn't installed: say so, and leave the page where it is.

## 2. Write the page

The folders above a page decide where it is filed:

```
<dropDir>/<Category>/<Folder>/<page-name>.html          a single file
<dropDir>/<Category>/<Folder>/<page-name>/index.html    a page with its own assets
```

- Run `ls` on `dropDir` first and reuse a category or folder that fits. Missing ones are created.
- If the user renamed or moved a folder, a page written to its old path goes to where the folder is now.
  `file` in the answer says where that is, so use that path from then on.
- A page written directly into `dropDir` goes to the Inbox. Use that when no category is clear.
- To update a page, write to the same path again, or to the `file` from the last answer. That also works
  after the user moved the page, or renamed or moved a folder around it. PageDock keeps earlier versions, and counts
  saves within two minutes as one.
- Write built output, not source. JSX, TSX and Markdown must become HTML first.
- Pages must work offline, so put styles, scripts and images in the file or next to it. PageDock
  saves files loaded from public CDNs, but calls that the page makes to web APIs still need internet.
- Never put passwords, API keys or tokens in a page.

Add these tags to `<head>` so that the page can be found and tracked:

```html
<title>Quarterly sales dashboard</title>
<meta name="pagedock:source" content="claude">
<meta name="pagedock:tags" content="sales, dashboard">
```

`source` is the AI or tool that made the page, for example `claude`, `chatgpt`, `gemini` or `cursor`.

## 3. Tell PageDock

```sh
curl -sS -m 60 -X POST "<notifyUrl>" -H 'Content-Type: application/json' -d '{"path":"<absolute path you wrote>"}'
```

The answer holds the page's address:

```json
{"ok":true,"pages":[{"name":"Quarterly sales dashboard","url":"http://abc123.localhost:8080/","link":"http://localhost:8080/p/abc123","version":1,"file":"..."}],"problems":{}}
```

Give the user `link`, which keeps working if the page is renamed or moved. If `problems` isn't
empty, fix what it says and send the request again.

If the request can't connect, PageDock isn't running. The file is safe: PageDock picks it up the
next time it opens. Tell the user that instead of retrying.
