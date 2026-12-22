# Tapal

Plan and schedule social posts from your own computer or home server. Free, open source, one small program, no domain needed.

For Facebook, Instagram, Threads, X, and LinkedIn (your profile and a company Page).

> **Practice mode only, for now.** Tapal cannot connect to real accounts yet. You can write, plan and schedule, and Tapal pretends to post. Nothing reaches a real platform.

- **Installing it:** this page
- **Using it:** [GUIDE.md](GUIDE.md), also inside Tapal under **Guide**
- **What is planned:** [PLAN.md](PLAN.md)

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

**5. Open `http://<the server's address>:8080`.** If it does not open, `journalctl -u tapal` says why.

**Keep it on your home network.** Do not open this port to the internet: the connection is not encrypted. To reach Tapal from outside, use a private network such as Tailscale or WireGuard.

## Settings in `.env`

| Name | What it does |
|---|---|
| `TAPAL_PASSWORD` | Your password, at least 8 characters. Changing it logs every device out |
| `TAPAL_MOCK` | Practice mode. Has to be `true` in this version |
| `TAPAL_ADDR` | `127.0.0.1:8080` for this computer only, `0.0.0.0:8080` for your network. Change `8080` if another program uses it |
| `TAPAL_DATA_DIR` | Where posts and files are kept. Normally `./data` |

Restart Tapal after a change. On a server the file is `/etc/tapal.env`. Never share this file or add it to Git.

## Back up

A backup is one zip with your posts and files. Tapal can keep running.

```sh
./tapal backup my-backup.zip
```

On Windows, use `.\tapal.exe` instead of `./tapal`, here and below. On a server, as root:

```sh
cd /var/lib/tapal && runuser -u tapal -- tapal backup my-backup.zip
```

Each backup needs a new file name. Keep it on another machine, together with a copy of your `.env`, which is not inside.

## Restore

1. Stop Tapal.
2. Rename the `data` folder, for example to `data-old`. Tapal never restores over existing posts.
3. Run `./tapal restore my-backup.zip`
4. Start Tapal. Posts still to come are now drafts, so nothing goes out twice. Schedule them again, and look at anything marked **Check this**.

If nothing has been posted since the backup, `./tapal restore my-backup.zip keep-schedule` keeps the schedule.

On a server, as root, with the zip in `/var/lib/tapal`:

```sh
systemctl stop tapal
cd /var/lib/tapal
mv data data-old
chown tapal my-backup.zip
runuser -u tapal -- tapal restore my-backup.zip
systemctl start tapal
```

## Update

1. Make a backup.
2. In the `tapal` folder, run `git pull`, then `go build .`
3. Stop Tapal and start it again. It updates your data by itself.

On a server, build it as in step 1 of [Run it on a server](#run-it-on-a-server), copy it over, then run `install -m 755 tapal /usr/local/bin/tapal` and `systemctl restart tapal`.

An older Tapal cannot open data from a newer one, so keep that backup until you are happy.

## Help and changes

Found a problem? Open an issue with what you did, what happened and what you expected. Leave out passwords and keys.

Changing the code? Run `go vet ./...` and `go test ./...` first. [PLAN.md](PLAN.md) explains how Tapal works.

## License

[AGPL-3.0](LICENSE)
