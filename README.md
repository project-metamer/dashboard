# Metamer Dashboard

A calm project tracker for a build that goes in stages. It shows one next step at a time, runs as a Windows app or in a browser, and can make a view-only website of your progress.

It was made for Project Metamer, a homemade anomaloscope. The program was written by Claude, an AI made by Anthropic, at the project owner's direction.

Project Metamer is by Simurgh Works. Simurgh, the great bird of Persian legend, is سیمرغ [s̪iˈmo̞ɾɢ̥] in Persian.

## Build and run

1. Install [Go](https://go.dev/dl).
2. Clone this repository and open PowerShell in its folder.
3. Run `.\build.ps1`.
4. Open `bin\Metamer Dashboard.exe`, or `bin\Metamer Website.exe` for the browser version.

The first run starts with a small example project. To track your own, close the program and edit `bin\data\tracker.json`. An optional `maker` section puts a name, and how to say it, under the project name.

The browser version also runs on macOS and Linux: `go run ./cmd/website`, with `METAMER_DATA` set to the folder where the data should go.

## The public site

The Publish website page writes a folder of plain files, `public-site`, that any static host can serve. If `tracker.json` has a `publish` section with a `repo` and a `site` address, the button also sends the files to the `site` folder of that Git repository, using Git and your own GitHub sign-in. `tracker/public.go` lists every field that may be published. Notes, history, step notes and steps you added are not on that list. Decisions, questions and written results stay private until you choose to show them. Prices are left out unless you turn them on.

`tracker/public_test.go` puts a marker in each place an owner can type and checks that it never reaches the files.

## AI use

The AI use page lists what the AI was used for, by stage and by planning, execution or review. Amounts are rough estimates at pay-per-use prices, kept apart from what the owner really paid. Every entry is private until the owner shows it, and the "Leave out every price" setting removes the amounts from the website too.

## The chat record

The tracker can hold a copy of the planning chat. It is a private page in the app, and **the website has no chat page**. Publishing leaves the chat out whatever the data folder says.

To bring the page back, set `chatFrom` in `tracker/chat.go` to that day's date and build again. Approvals given before that date do not count, so the owner has to approve the record again. The rest of this section then applies in full.

- `chat-record.json`, in the data folder, keeps every message exactly as the chat service returned it, with a SHA-256 checksum for each. The programs never change it, and they refuse to publish if a message no longer matches its checksum.
- `chat-review.json` says what to hold back: whole messages, some words in one, or the name of an attached file. A thread's title is published only if its first message is. Nothing is published until the owner clicks Approve on the Chat record page. New messages, and messages edited after approval, wait for another look.
- Viewers see a marker wherever something was held back. Message text is only ever set as plain text, so nothing in it can run.
- To add messages: `go run ./cmd/chatrecord -data <data folder> page.json`, where `page.json` is a saved page of the main chat, of one thread, or of the thread list with its titles. Add as many pages as you like at once.

`tracker/chat_test.go` checks that held back and unapproved words never reach the files.

## Where things are

| Path | What it is |
|---|---|
| `main.go` | The desktop window, using [Wails 3](https://v3.wails.io) |
| `cmd/website` | The browser version. It answers only on your own computer |
| `cmd/chatrecord` | Adds messages to the private chat record |
| `tracker` | The data, every change that can be made to it, and the public export |
| `site` | The published site for Project Metamer, sent here by the Publish button |
| `wrangler.jsonc` | Tells Cloudflare where to serve `site`. Change it for your own project |
| `web` | The pages: plain HTML, CSS and JavaScript, with no build step |

## Design rules

Warm colors, no animation, no flashing. Nothing is told by color alone, and red and green are never used together.

## License

The code is under the MIT License, in `LICENSE`. It covers this dashboard only, not the anomaloscope's design files.

The font is Atkinson Hyperlegible Next, under the license in `web/fonts/LICENSE.txt`.
