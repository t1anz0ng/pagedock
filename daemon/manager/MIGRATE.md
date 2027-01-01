Move my existing AI-made pages into PageDock, the page library on this Mac. Copy them. Leave every original exactly where it is, unchanged.

1. Read ~/.pagedock/config.json. `dropDir` is the folder to copy into, and `notifyUrl` is the address to call at the end. If the file is missing, stop and tell me to open PageDock first. Run `find` on `dropDir` to see what is already there.

2. Find candidates. Look in ~/Downloads, ~/Desktop, ~/Documents and the folders where I keep projects. Ask me if you don't know where those are. Look for:
   - Artifacts and canvases saved from Claude, ChatGPT, Gemini and other AI tools
   - Reports, dashboards, slides, prototypes, demos and small games that are single HTML files
   - Static sites and built web apps, meaning a folder with an index.html that works without a server
   Skip node_modules, .git, ~/Library, caches, test fixtures, coverage reports, generated API docs, email templates, saved copies of other people's websites, and source that still needs a build. Skip anything that is already in `dropDir`.

3. Show me the list before copying anything: title, where it is, which AI made it if you can tell, and the category and folder you suggest. Use a few broad categories, and reuse the ones already in `dropDir`. Point out pages that contain passwords, API keys or private data, and leave those out unless I say otherwise. Then wait for my answer.

4. Copy what I approve:
   - Prepare each copy in `<dropDir>/.staging/`, which PageDock ignores. Use `cp -Rp`, which keeps the original dates.
   - In the copy only, add what you know to <head>: a <title> if there is none, `<meta name="pagedock:source" content="claude">` (or chatgpt, gemini, cursor and so on) and `<meta name="pagedock:tags" content="...">`. Leave out the source if you aren't sure. Then run `touch -r <original> <copy>` so that the date stays right.
   - Move the finished copy to `<dropDir>/<Category>/<Folder>/<page-name>.html`, or for a page with its own files to `<dropDir>/<Category>/<Folder>/<page-name>/index.html`. Never replace something that is already there. Pick another name instead.
   - Remove `.staging` when you are done.

5. Run `curl -sS -m 300 -X POST "<notifyUrl>"`. The answer lists each page with its link, and anything that went wrong under `problems`.

6. Tell me how many pages came in, what you skipped and why, and what needs my attention. Artifacts that exist only in my Claude or ChatGPT account aren't files on this Mac, so remind me that I need to download those first.
