# Tapal

**Plan and schedule social posts from your own computer or home server.** Free and open source, one small program, no domain needed.

For Facebook, Instagram, Threads, X, and LinkedIn (your profile and a company Page).

![The home page: a strip of two weeks, with the planned posts for each day below it](docs/images/home.png)

> **Early version.** Tapal starts in practice mode: you can write, plan and schedule, and it pretends to post. Posting for real is built for Facebook Pages, Instagram, Threads, X, LinkedIn profiles and LinkedIn Pages, and it is new, so [start with a small post](GUIDE.md#posting-for-real).

[What it does](#what-it-does) · [Install](#install) · [Run it on a server](#run-it-on-a-server) · [Settings](#settings-in-env) · [Back up](#back-up) · [Update](#update) · [The code](#the-code) · [User guide](GUIDE.md) · [Plan](PLAN.md)

## What it does

![Writing a post, with the text on the left and a Facebook preview on the right](docs/images/composer.png)

**Writing**

- One post for several platforms, with a preview for each
- A separate version for one platform, with its own text, files and time
- Photos, videos, GIFs and PDFs, plus Reels, Stories and LinkedIn swipe carousels
- Chains on Threads, with a button that splits a long text
- Alt text, first comments and replies, video covers, Threads topics, who can reply on Threads and X, AI and paid partnership labels, and who can see a LinkedIn post
- Saved texts, such as hashtags or your address, to add with two taps
- Checks each platform's limits before you schedule, and converts pictures only where a platform needs it

**Planning**

- Two weeks at a glance, a month view, and dragging posts to another day
- Usual posting times for each platform
- A warning when the same text already went out on a platform, or is planned there
- A log of everything that went out, for Excel or Google Sheets
- Ideas: posts that belong together, to schedule, move or copy at once
- Import a whole month from [folders on your computer](GUIDE.md#importing-from-folders)

**Reliable by design**

- Never sends a post again when it is unsure whether it went out. It asks you to look first
- Nothing can be scheduled in the past, and a post more than an hour late is held back
- Drafts save themselves, and most actions can be undone
- Alerts on your phone when a post fails or a login is about to end, and a setup check that says what is wrong
- Reminders, if you want them, to answer comments and to read your notes on the day
- An estimate of what X charges for each post, and a monthly limit that stops posts over it
- Backup and restore with one command

**Yours**

- Your posts and files stay on your machine. No account with us, no tracking
- Works on Windows, macOS and Linux, and on your phone, where you can [put it on the home screen](GUIDE.md#tapal-on-your-home-screen)
- For one person, with one password

## Install

You need [Go](https://go.dev/dl/) 1.27.5 or newer, and [Git](https://git-scm.com/downloads). There are no ready-made downloads yet.

**1. Get Tapal and build it**

Mac and Linux:

```sh
git clone https://github.com/bhupendpatil/tapal.git
cd tapal
go build .
cp .env.example .env
```

Windows (PowerShell):

```powershell
git clone https://github.com/bhupendpatil/tapal.git
cd tapal
go build .
copy .env.example .env
```

**2. Choose a password.** Open `.env` in a text editor and fill in `TAPAL_PASSWORD`, with at least 8 characters. Leave the rest as it is.

**3. Start it** from the same folder: `./tapal` on Mac and Linux, `.\tapal.exe` on Windows.

**4. Open <http://localhost:8080>** and log in with your password.

To stop Tapal, press `Ctrl+C` in its window. Your posts are kept.

**Tapal has to be running when a post is due.** If your computer sleeps or is switched off at that time, the post waits. More than an hour late, it is marked as missed instead of being sent. For a schedule you can rely on, use a machine that is always on.

Next: [make your first post](GUIDE.md#your-first-post-in-two-minutes).

## Run it on a server

For Debian or Ubuntu with systemd, including a Proxmox container (CT). This setup has not been tried on many machines yet, so please report what goes wrong.

**1. Build it for the server** on your own computer. Use `arm64` instead of `amd64` for a Raspberry Pi or another ARM machine.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/tapal .
```

In a new PowerShell window, run `$env:CGO_ENABLED=0; $env:GOOS="linux"; $env:GOARCH="amd64"` first, then `go build -o dist/tapal .`

**2. Let other devices reach it.** In `.env`, set `TAPAL_ADDR=0.0.0.0:8080`.

**3. Copy three files to the server:** `dist/tapal`, `.env` and `deploy/tapal.service`.

**4. On the server, as root,** in the folder with those files:

```sh
install -m 755 tapal /usr/local/bin/tapal
install -m 600 .env /etc/tapal.env
install -m 644 tapal.service /etc/systemd/system/tapal.service
useradd --system --shell /usr/sbin/nologin tapal
systemctl daemon-reload
systemctl enable --now tapal
```

**5. Open `http://<the server's address>:8080`.** If it does not open, `journalctl -u tapal` says why. Your phone, on the same Wi-Fi, opens the same address, and can [keep Tapal on its home screen](GUIDE.md#tapal-on-your-home-screen).

**Keep it on your home network.** Do not open port 8080 to the internet: the connection is not encrypted. To reach Tapal from outside, use a private network such as Tailscale or WireGuard.

## Settings in `.env`

| Name | What it does |
|---|---|
| `TAPAL_PASSWORD` | Your password, at least 8 characters. Changing it logs every device out |
| `TAPAL_MOCK` | `true` is practice mode. `false` [posts for real](GUIDE.md#posting-for-real), and needs its own `TAPAL_DATA_DIR` |
| `TAPAL_ADDR` | `127.0.0.1:8080` for this computer only, `0.0.0.0:8080` for your network. Change `8080` if another program uses it |
| `TAPAL_DATA_DIR` | Where posts and files are kept. Normally `./data` |
| `TAPAL_BASE_URL` | Only for a server with its own `https://` address: that address, for example `https://tapal.example.ts.net`. Platforms send you back there after you log in |
| `TAPAL_MEDIA_URL`, `TAPAL_MEDIA_ADDR` | The public address where Instagram and Threads fetch your files, and where Tapal waits for it. The [guide](GUIDE.md#a-public-address-for-files) shows how to make one |
| `LINKEDIN_PAGE_CLIENT_ID`, `LINKEDIN_PAGE_CLIENT_SECRET` | Keys of a second LinkedIn app, for your company Page. LinkedIn [has to approve it](GUIDE.md#preparing-linkedin) |
| `LINKEDIN_CLIENT_ID`, `LINKEDIN_CLIENT_SECRET` | Keys of your own LinkedIn app. The [guide](GUIDE.md#preparing-linkedin) shows how to get them |
| `FACEBOOK_APP_ID`, `META_SYSTEM_USER_TOKEN` | Your own Meta app, and the token of its system user, for Facebook and Instagram. The [guide](GUIDE.md#preparing-facebook) shows how to get them |
| `THREADS_APP_ID`, `THREADS_APP_SECRET` | Keys for Threads, from your own Meta app. The [guide](GUIDE.md#preparing-threads) shows how to get them |
| `X_CLIENT_ID`, `X_CLIENT_SECRET` | Keys of your own X app. X charges for each post. The [guide](GUIDE.md#preparing-x) shows how to get them |
| `TAPAL_SECRET_KEY` | Locks your platform logins. `tapal key` prints one. Keep it with your backups: without it, you connect your accounts again |

Restart Tapal after a change. On a server the file is `/etc/tapal.env`. Never share this file or add it to Git.

## Back up

A backup is one zip with your posts and files. Tapal can keep running.

```sh
./tapal backup my-backup.zip
```

On Windows, use `.\tapal.exe` instead of `./tapal`, here and below. On a server, as root:

```sh
cd /var/lib/tapal && runuser -u tapal -- env TAPAL_DATA_DIR=./data tapal backup my-backup.zip
```

If you changed `TAPAL_DATA_DIR`, for example to `./data-live`, put that folder in this command and the ones below. Tapal says which folder it saved.

Each backup needs a new file name. Keep it on another machine, together with a copy of your `.env`, which is not inside.

## Restore

1. Stop Tapal.
2. Rename your data folder, for example from `data` to `data-old`. Tapal never restores over existing posts.
3. Run `./tapal restore my-backup.zip`
4. Start Tapal. Posts still to come are now drafts, so nothing goes out twice. Schedule them again, and look at anything marked **Check this**.

If you post to X, Tapal has forgotten what it cost since the backup. Compare with the console of X, and lower your limit in **Settings** for the rest of the month.

If nothing has been posted since the backup, `./tapal restore my-backup.zip keep-schedule` keeps the schedule.

On a server, as root, with the zip in `/var/lib/tapal`:

```sh
systemctl stop tapal
cd /var/lib/tapal
mv data data-old
chown tapal my-backup.zip
runuser -u tapal -- env TAPAL_DATA_DIR=./data tapal restore my-backup.zip
systemctl start tapal
```

## Update

1. Make a backup.
2. In the `tapal` folder, run `git pull`, then `go build .`
3. Stop Tapal and start it again. It updates your data by itself.

On a server, build it as in step 1 of [Run it on a server](#run-it-on-a-server), copy it over, then run `install -m 755 tapal /usr/local/bin/tapal` and `systemctl restart tapal`.

An older Tapal cannot open data from a newer one, so keep that backup until you are happy.

## The code

Go, SQLite, and plain HTML, CSS and JavaScript. No build step for the page, and everything ends up in one program.

| Where | What is in it |
|---|---|
| `main.go` | Starting up, `.env`, commands |
| `internal/post/` | What a post is, and what every platform has to offer (`Publisher`) |
| `internal/store/` | The database: posts, ideas, accounts with their encrypted logins, files, upgrades, backup and restore |
| `internal/media/` | What each platform accepts, converting pictures, reading videos, making LinkedIn carousels |
| `internal/schedule/` | Getting posts ready, sending what is due, checking unclear answers, and the practice platform |
| `internal/meta/`, `internal/linkedin/`, `internal/x/` | Connecting to a platform, and posting there. `meta` has everything from Meta, because it all works alike |
| `internal/public/` | The only part the internet may reach: it hands pictures to platforms that fetch them |
| `internal/alert/` | Sending alerts to ntfy, Discord, Slack or any web address |
| `internal/folder/` | Reading ideas from folders |
| `internal/web/` | The web server: login, and every request from the page |
| `internal/web/static/` | The page. `js/` has one file for each part of it, and `index.html` loads them in order. `app/` has the icons, and the manifest that lets a phone install Tapal |
| `internal/testkit/` | What the tests share: a pretend platform, a clock, test pictures |
| `docs/api/` | What each platform's API allows, with sources |
| `deploy/` | The service file for a server |

Tests sit next to the code: `posts.go` has `posts_test.go`.

## Help and changes

**Found a problem?** Open an issue with what you did, what happened and what you expected. Leave out passwords and keys.

**Changing the code?**

1. Run it with `go run .` and open <http://localhost:8080>. Practice mode never posts anything.
2. Read the part of [PLAN.md](PLAN.md) about what you are changing. It explains the reasons behind the rules.
3. Add a test for new behaviour, then run `gofmt -l .`, `go vet ./...` and `go test ./...`. They should all pass, and `gofmt` should list nothing.
4. If you change what the user sees, change [GUIDE.md](GUIDE.md) too. It is also the guide page inside Tapal.

## License

[AGPL-3.0](LICENSE)
