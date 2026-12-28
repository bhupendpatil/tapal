# Helping with Tapal

Thank you for looking. You can help without writing code: [trying a platform with a real account](docs/real-tests.md) is what Tapal needs most right now.

**Contents:** [Ways to help](#ways-to-help) · [Start in five minutes](#start-in-five-minutes) · [What fits](#what-fits) · [Rules that keep posts safe](#rules-that-keep-posts-safe) · [The code](#the-code) · [Common changes](#common-changes) · [Before you send it](#before-you-send-it)

## Ways to help

| You | Do this |
|---|---|
| use one of the platforms | [Try something from the list](docs/real-tests.md) and say what happened |
| found a problem | [Open an issue](https://github.com/bhupendpatil/tapal/issues/new/choose) with what you did, what happened and what you expected |
| found a security problem | Follow [SECURITY.md](SECURITY.md), and do not open an issue that describes it |
| got stuck in the guide | Say where. An unclear step is a bug |
| want to write code | Pick something from [good places to start](#good-places-to-start) |

For anything bigger than a small fix, open an issue first. Then nobody writes something that does not fit, or that someone else is already doing.

### Good places to start

- **PDFs of more than 300 pages.** LinkedIn refuses them. Tapal could say so before a post is scheduled (`internal/media`).
- **Browser tests.** The page has no automated tests in this project yet, only the server does. Open an issue about the tool first, as it would be the first dependency of the page.
- **Other computers.** Install Tapal on Windows, on a Mac or on a phone's home screen with only the README and the guide, and fix what was unclear.
- **OAuth for AI apps.** Some accept only that. Bigger, so talk about it first (`internal/web/mcp.go`).

## Start in five minutes

You need [Go](https://go.dev/dl/) 1.27.5 or newer. There is nothing else to install, and no build step for the page.

```sh
git clone https://github.com/bhupendpatil/tapal.git
cd tapal
go run .
```

Choose a password, and open <http://localhost:8080>. Tapal starts in practice mode, which never posts anything, so you need no keys and no accounts.

The page and the guide are built into the program: after a change to them, stop Tapal with `Ctrl+C` and start it again.

## What fits

Tapal wants to be the easiest and most reliable scheduler for **one person**. Not the one with the most features. [PLAN.md](PLAN.md) gives the reasons.

- **Fits:** fewer steps, clearer words, fewer ways to get something wrong, and what a platform's own API allows.
- **Does not fit:** teams, an inbox, picture or video editors, a hosted service, an AI of its own.
- **Never:** scripts that click or type on a platform's website. Platforms forbid it, and users could lose their accounts.
- **A new dependency** needs a strong reason. Tapal uses Go's standard library, SQLite and one package for pictures.

## Rules that keep posts safe

1. **Never send twice.** An answer that did not arrive does not mean that the post did not. Only return `Rejected`, `RetryLater` or `NotThere` when it certainly is not out. With anything else, Tapal stops and asks the user.
2. **The server checks everything.** The page checks too, but only to help while someone is typing.
3. **Nothing goes out in the past,** and nothing more than an hour late.
4. **Keys and logins stay secret.** They are never in a log, a message, a test or an issue.
5. **Say it plainly.** Every text is for someone who does not know what an API is: what happened, and what to do now.

## The code

Go, SQLite, and plain HTML, CSS and JavaScript. Everything ends up in one program.

**How a post travels:** the page sends it to `internal/web`, which checks it. `internal/store` keeps it. `internal/schedule` picks it up when it is due and hands it to the `Publisher` of its platform, in steps: **Prepare** uploads what is not public yet, **Publish** makes it public, **Check** looks for it if the answer was unclear, and **Comment** adds the first comment. [`internal/post/publisher.go`](internal/post/publisher.go) says exactly what each one promises.

| Where | What is in it |
|---|---|
| `main.go`, `first.go` | Starting up, the first start, `.env`, commands |
| `internal/post/` | What a post is, and what every platform has to offer (`Publisher`) |
| `internal/store/` | The database: posts, ideas, accounts with their encrypted logins, files, upgrades, backup and restore |
| `internal/media/` | What each platform accepts, converting pictures, reading videos, making LinkedIn carousels |
| `internal/schedule/` | Getting posts ready, sending what is due, checking unclear answers, how posts did, and the practice platform |
| `internal/meta/`, `internal/linkedin/`, `internal/x/`, `internal/youtube/` | Connecting to a platform, and posting there. `meta` has Facebook, Instagram and Threads, because they work alike |
| `internal/public/` | Handing files to platforms that fetch them |
| `internal/alert/` | Sending alerts to ntfy, Discord, Slack or any web address |
| `internal/folder/` | Reading ideas from folders |
| `internal/web/` | The web server: login, every request from the page, and AI apps (`mcp.go`) |
| `internal/web/static/` | The page. `js/` has one file for each part of it, and `index.html` loads them in order. `app/` has the icons, and the manifest that lets a phone install Tapal |
| `internal/testkit/` | What the tests share: a pretend platform, a clock, test pictures |
| `docs/api/` | What each platform's API allows, with sources |
| `docs/real-tests.md` | What has been tried with real accounts, and what has not |
| `Dockerfile`, `docker-compose.yml`, `deploy/` | Running Tapal in a container, or as a service on a server |
| `release/`, `.github/` | Making the downloads, the tests that GitHub runs, and the forms for issues |

Tests sit next to the code: `posts.go` has `posts_test.go`. `internal/post` depends on nothing else in Tapal, and platforms do not know about the page.

## Common changes

**A limit of a platform changed**

1. Correct it in `docs/api/`, with a link to the platform's own page.
2. Change it in `internal/media/limits.go` or `extras.go`, **and** in `internal/web/static/js/limits.js`. Both have to say the same.
3. Change the table in the guide, under "What each platform takes".

**A new choice for a post,** such as a label

1. Add it to `Options` in `internal/post/post.go`.
2. Refuse wrong values in `check` in `internal/web/posts.go`, and in `internal/media/extras.go` if it depends on the platform.
3. Send it in the platform's package, with a test against its pretend server.
4. Show it in `index.html` and `js/composer.js`, and in the preview in `js/previews.js`.
5. Let AI apps use it only if it cannot surprise the user: `aiOptions` and `aiTools` in `internal/web/mcp.go`.
6. Explain it in the guide.

**A new column in the database**

Add a step at the end of `migrations` in `internal/store/schema.go`. Never change an older step: other people's data has been through it already.

**A new platform**

Talk about it in an issue first. Then write what its API allows in `docs/api/`, and add a package with a `Publisher`. YouTube is the newest one to copy from: `internal/youtube` is the package, and searching the project for `"yt"` and `yt:` shows the other places that know about it.

## Before you send it

```sh
gofmt -l .
go vet ./...
go test ./...
```

`gofmt` has to print nothing, and the others have to pass. GitHub runs the same on Windows and Linux.

- **One change at a time.** Small ones are looked at sooner.
- **A test** for new behaviour, and for a bug one that fails without your fix. Tests never talk to a real platform.
- **Changed the page?** Look at it in light and dark, on a narrow window of 390 pixels, and with only the keyboard. Add a picture to the pull request.
- **Changed what the user sees?** Change [GUIDE.md](GUIDE.md) too. It is also the guide inside Tapal.
- **However you wrote it,** you have understood it and tried it.

Be kind and patient with each other, here and in issues. Your change is published under the same licence as Tapal, [AGPL-3.0](LICENSE).
