# Metamer Dashboard

A calm project tracker for a build that goes in stages. It shows one next step at a time, runs as a Windows app or in a browser, and can make a view-only website of your progress.

It was made for Project Metamer, a homemade anomaloscope. The program was written by Claude, an AI made by Anthropic, at the project owner's direction.

## Build and run

1. Install [Go](https://go.dev/dl).
2. Clone this repository and open PowerShell in its folder.
3. Run `.\build.ps1`.
4. Open `bin\Metamer Dashboard.exe`, or `bin\Metamer Website.exe` for the browser version.

The first run starts with a small example project. To track your own, close the program and edit `bin\data\tracker.json`.

The browser version also runs on macOS and Linux: `go run ./cmd/website`, with `METAMER_DATA` set to the folder where the data should go.

## The public site

The Publish website page writes a folder of plain files, `public-site`, that any static host can serve. If `tracker.json` has a `publish` section with a `repo` and a `site` address, the button also sends the files to the `site` folder of that Git repository, using Git and your own GitHub sign-in. `tracker/public.go` lists every field that may be published. Notes, history, step notes and steps you added are not on that list. Decisions, questions and written results stay private until you choose to show them. Prices are left out unless you turn them on.

`tracker/public_test.go` puts a marker in each place an owner can type and checks that it never reaches the files.

## Where things are

| Path | What it is |
|---|---|
| `main.go` | The desktop window, using [Wails 3](https://v3.wails.io) |
| `cmd/website` | The browser version. It answers only on your own computer |
| `tracker` | The data, every change that can be made to it, and the public export |
| `site` | The published site for Project Metamer, sent here by the Publish button |
| `wrangler.jsonc` | Tells Cloudflare where to serve `site`. Change it for your own project |
| `web` | The pages: plain HTML, CSS and JavaScript, with no build step |

## Design rules

Warm colors, no animation, no flashing. Nothing is told by color alone, and red and green are never used together.

## License

The code is under the MIT License, in `LICENSE`. It covers this dashboard only, not the anomaloscope's design files.

The font is Atkinson Hyperlegible Next, under the license in `web/fonts/LICENSE.txt`.
