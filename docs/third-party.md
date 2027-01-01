# Third-party software

PageDock is built with these open source projects. [`daemon/go.mod`](../daemon/go.mod) lists everything, including what they depend on.

| Project | Used for | License |
| --- | --- | --- |
| [Caddy](https://github.com/caddyserver/caddy) | Serving pages | [Apache 2.0](https://github.com/caddyserver/caddy/blob/master/LICENSE) |
| [fsnotify](https://github.com/fsnotify/fsnotify) | Watching folders | [BSD 3-Clause](https://github.com/fsnotify/fsnotify/blob/main/LICENSE) |
| [compress](https://github.com/klauspost/compress) | Reading compressed files | [BSD 3-Clause, with parts under Apache 2.0 and MIT](https://github.com/klauspost/compress/blob/master/LICENSE) |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | Reading HTML | [BSD 3-Clause](https://pkg.go.dev/golang.org/x/net?tab=licenses) |
| [esbuild](https://github.com/evanw/esbuild) | Turning React code into pages | [MIT](https://github.com/evanw/esbuild/blob/main/LICENSE.md) |
| [React](https://github.com/facebook/react) 19.3.1, with react-dom and scheduler 0.28.0 | Put into pages made from React code | [MIT](https://github.com/facebook/react/blob/main/LICENSE) |
| [Tailwind CSS](https://github.com/tailwindlabs/tailwindcss) 4.3.5, `@tailwindcss/browser` | Put into those pages when they use it | [MIT](https://github.com/tailwindlabs/tailwindcss/blob/main/LICENSE) |
| [shadcn/ui](https://github.com/shadcn-ui/ui) 3.0.0 | Its default colors, for those pages | [MIT](https://github.com/shadcn-ui/ui/blob/main/LICENSE.md) |

All of these licenses allow PageDock itself to use the MIT License. They still apply to each project's own code, and ask for its copyright and license text to stay with copies of the app. The other projects that are built in use the Apache 2.0, BSD, MIT or CC0 license, except [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql), which comes with Caddy and uses the Mozilla Public License 2.0. It is used unchanged.

Every copy of the app carries all of these texts in `PageDock.app/Contents/Resources/ThirdPartyLicenses.txt`. The build makes that file from the modules it uses, with [`scripts/licenses.sh`](../scripts/licenses.sh), and from the license files in [`daemon/ingest/web`](../daemon/ingest/web).

Other libraries that React code asks for, and the parts of shadcn/ui, aren't in the app. PageDock downloads them from [esm.sh](https://esm.sh) and [jsDelivr](https://www.jsdelivr.com) when it makes the page.
