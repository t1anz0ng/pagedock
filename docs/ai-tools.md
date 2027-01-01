# Pages from AI tools

What each tool makes, where it keeps it, and how it gets into PageDock. The short version is in the [README](../README.md#supported-tools).

Checked on 1 January 2027 against PageDock 0.0.8 and the makers' documentation. What PageDock does comes from its code. What the tools do
comes from the linked pages, and not every path was tried in the tool itself. Tools change often, so check the links before you build on this.

## What PageDock accepts

- An HTML or SVG file, a folder or a zip with an HTML page in it, or HTML from the clipboard.
- A React component in one file, pasted or added as a `.jsx` or `.tsx` file. PageDock puts React, Tailwind and the libraries it uses into the page.
  Other libraries than those two need internet once, while the page is made. A `.jsx` or `.tsx` file that is only saved in the Vault doesn't become a page.
- Not Markdown, and not a project that still has to be built. PageDock says so when you add one. If the built folder (`dist`, `build` or `out`) is there,
  PageDock uses that.
- Only files. Apps that need their own server or database don't run.

There are three ways in:

- **Direct.** The agent has the PageDock skill and saves the page itself.
- **Import.** PageDock reads what the Claude desktop app saved on this Mac, or an agent follows the import prompt.
- **By hand.** You export or copy the page and add it.

The skill goes to `~/.claude/skills` for Claude Code and to `~/.agents/skills` for other agents. The documentation of
[Codex](https://learn.chatgpt.com/docs/build-skills), [Cursor](https://cursor.com/docs/skills), [Gemini CLI](https://geminicli.com/docs/cli/skills/),
[Antigravity](https://antigravity.google/docs/skills/) and [GitHub Copilot](https://docs.github.com/en/copilot/concepts/agents/about-agent-skills)
says that they read the second folder. Agents that run in the cloud can't reach PageDock on your Mac.

The source label on a page, such as Lovable or Perplexity, only says where a page came from. It doesn't mean that PageDock can import from that tool.

## Overview

| Tool | What it makes | Where it is kept | How to get it out | PageDock 0.0.8 |
| --- | --- | --- | --- | --- |
| Claude artifacts | Web pages | Claude account | Export as HTML | Import, or by hand |
| Claude Docs and Slides | Claude's own formats | Claude account | Docs as HTML and others. Slides as PowerPoint or PDF. | Docs by hand. Slides no. |
| Claude Design | Designs with artboards | Claude account | Standalone HTML, zip, PDF, PNG | Import if opened in the app, or by hand |
| Claude Code, Codex, Gemini CLI | Files you ask for, including HTML | Your project | Already a file | Direct |
| Cursor canvas | `.canvas.tsx` source | A folder of Cursor's on your Mac | A link for teammates | No |
| ChatGPT | HTML, React and SVG code blocks | The chat | Copy the code | By hand: HTML, SVG, and React in one file |
| ChatGPT visualizations and Sites | Interactive views, hosted sites | ChatGPT | Varies | No, unless you get an HTML file |
| Google Antigravity | Markdown, media, HTML widgets | The conversation | Export Artifact | Direct, or by hand |
| Gemini Canvas | Docs, slides, apps | Gemini account | Copy the code | By hand: HTML, and React in one file |
| v0 | Next.js apps | v0 account | Code, GitHub | After a static build |
| Lovable | React apps, often with a server | Lovable account | Zip, Git | Older apps after a build |
| Manus | Websites and apps | Manus account or a local folder | Code | After a static build |
| Perplexity | HTML apps and presentations | Perplexity account | Download for presentations; unclear for apps | By hand, if you get an HTML file |

## Claude

**Artifacts** are pages on claude.ai, and Claude Code publishes them from an HTML file.
They can be [exported as HTML](https://academy.claude.com/tutorials/build-custom-artifacts-with-claude). In that copy, the parts that save entries, use
Claude or use connected tools stop working. Artifacts made in a chat before 16 September 2026 are
[legacy artifacts](https://support.claude.com/en/articles/17153992-what-are-artifacts-and-how-do-i-use-them) with a download of their own.

PageDock brings them in two ways:

- **Claude app** reads artifacts that were opened in the desktop app on this Mac. Ones that were never opened, or that the app has cleared, aren't there.
- **Claude Code…** or **Copy Prompt** has an agent read the account. This also brings a copy of content that an artifact keeps on claude.ai.
  The copy no longer changes.

**Design** exports as a zip, PDF, PNG or standalone HTML, and **Docs** exports as HTML among others, according to
[the same article](https://support.claude.com/en/articles/17153992-what-are-artifacts-and-how-do-i-use-them). The Claude app import includes the
design boards you opened. The agent import leaves out Docs, Design, Data and Slides, because they aren't plain web pages.

See also [artifacts in Claude Code](https://code.claude.com/docs/en/artifacts).

## Cursor, now Grok Build

Cursor's own site and documentation now call it Grok Build. The README keeps the older name, because people still search for it.

[Canvases](https://cursor.com/docs/agent/tools/canvas) open next to the chat and can be published as a link for people in your team. Each one is a `.canvas.tsx` file on
your Mac, but it [needs Cursor's renderer and doesn't build as a React app elsewhere](https://forum.cursor.com/t/canvas-should-be-a-generic-file-type-not-a-cursor-proprietary-format/169057),
according to a reply on Cursor's forum. People have [asked for an export](https://forum.cursor.com/t/canvas-export-preview-to-png-pdf-usecanvasaction-exportcanvas/161763),
and we found no HTML export. The way around it is to ask the agent for an HTML page.

## ChatGPT and Codex

OpenAI [replaced canvas](https://help.openai.com/en/articles/6825453-chatgpt-release-notes) in newer models with writing blocks and code blocks (28 May 2026).
[Code blocks](https://help.openai.com/en/articles/20001246-working-with-writing-blocks-and-code-blocks-in-chatgpt) preview HTML, React and SVG, and can be
copied. All three work in PageDock. React code has to be one component in one file.

[Visualizations](https://learn.chatgpt.com/docs/visualizations) are interactive views in a chat. Their downloads vary by result.
[Sites](https://learn.chatgpt.com/docs/sites) are hosted by OpenAI. A site made from a local project has its source on your Mac, but it may need a build and a server.

**Codex** on your Mac writes ordinary files and reads the skill, so it can save pages directly.

## Google

**Antigravity** makes [artifacts](https://antigravity.google/docs/artifacts/) such as plans, walkthroughs, screenshots and recordings. Most are Markdown or media, which
PageDock doesn't take. [Generative UI](https://antigravity.google/docs/commands/generative-ui/) widgets are single HTML files, and **Export Artifact** saves a copy.
The copy doesn't have the app's theme colors, so it can look different.

**Gemini Canvas** shows an app's code in its [Code view](https://support.google.com/gemini/answer/16047321), where it can be copied. The help page lists exports to Docs, Slides and
Colab, and none to an HTML file. HTML and single React components can be pasted into PageDock. Gemini features and shared data inside an app won't work outside Gemini.

**Gemini CLI** writes ordinary files and reads the skill.

## App builders

These make whole projects, not pages. What works in PageDock is a static build: HTML, scripts and styles that need no server.

- **v0** makes [Next.js and React apps](https://v0.app/docs/faqs) that can be exported or synced with GitHub. Only apps that can be built as static files work.
- **Lovable** offers a [zip of the code](https://docs.lovable.dev/features/code-mode) on paid plans, and Git sync. Older React and Vite apps build to static files in `dist`.
  Newer ones [need a server](https://docs.lovable.dev/tips-tricks/external-deployment-hosting).
- **Manus** lets you [download the code](https://manus.im/docs/website-builder/code-control), or [build in a folder on your computer](https://manus.im/docs/website-builder/build-locally).

## Others

- **Perplexity** makes [apps and presentations in HTML](https://www.perplexity.ai/help-center/en/articles/12528830-creating-assets-with-perplexity-overview). The article describes
  downloads for documents, presentations and spreadsheets, and doesn't say how to download an app.
- **Microsoft Copilot Pages** can [run small apps in a page](https://support.microsoft.com/en-us/microsoft-365-copilot/build-lightweight-apps-within-microsoft-365-copilot-pages).
  We found no documented HTML export, so it isn't in the README.
- **GitHub Copilot** reads `~/.agents/skills`, so it should be able to save pages directly. This hasn't been tried with PageDock yet.

## Gaps worth closing

1. **Cursor canvas.** PageDock can't show one without Cursor's renderer. The skill could tell agents to make an HTML version when a canvas should be kept.
2. **Antigravity widgets.** They are already HTML files, so an import like the one for the Claude app may be possible. Where they are stored isn't documented.
