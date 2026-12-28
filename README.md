<img src="docs/images/icon-1024.png" alt="" width="88">

# Tapal

**Plan and schedule social posts from your own computer or server.** Write once, see how it looks on each platform, pick a day, and Tapal sends it. Free, open source, and one small program.

For **Facebook, Instagram, Threads, X, YouTube** and **LinkedIn** (your profile and a company Page).

![The calendar: a line at the top says what goes out next, with the week and its posts below it](docs/images/home.png)

> **Early version.** There is no finished download yet, so for now you build Tapal yourself, or run it on Dokploy. Posting for real is built for every platform above, but it is new, so [start with a small post](GUIDE.md#posting-for-real). YouTube is the newest, and has not been tried with a real channel yet.

## Quick start

You need [Go](https://go.dev/dl/) 1.27.5 or newer, and [Git](https://git-scm.com/downloads).

```sh
git clone https://github.com/bhupendpatil/tapal.git
cd tapal
go build .
./tapal
```

On Windows, the last line is `.\tapal.exe`. Choose a password, open <http://localhost:8080> and log in.

Tapal starts in **practice mode**: you can try everything, and nothing is really posted. Go on with [your first post](GUIDE.md#your-first-post-in-two-minutes).

## Contents

| I want to | Read |
|---|---|
| know what Tapal can do | [What it does](#what-it-does) · [What you can post where](#what-you-can-post-where) · [Plan with your AI app](#plan-with-your-ai-app) |
| install it | [Choose where it runs](#choose-where-it-runs) · [Your computer](#install-it-on-your-computer) · [Dokploy](#run-it-on-dokploy) · [A server](#run-it-on-a-server) |
| post for real | [Connect your platforms](#connect-your-platforms) |
| change a setting | [Settings](#settings) · [The secret key](#the-secret-key) |
| keep my posts safe | [Back up](#back-up) · [Restore](#restore) · [Update](#update) · [Commands](#commands) |
| know who can see what | [Security and privacy](#security-and-privacy) |
| fix a problem | [When something goes wrong](GUIDE.md#when-something-goes-wrong), in the guide |
| change the code | [For developers](#for-developers) |

There are two more documents:

- **[The guide](GUIDE.md)** explains how to use Tapal and how to connect each platform. It is also in Tapal itself, in the menu.
- **[The plan](PLAN.md)** says what comes next, and why things are the way they are.

## What it does

![Writing a post in three steps, with the text on the left and a preview on the right](docs/images/composer.png)

**Write**

- One question at a time: where, what and when. Or everything on one page
- One post for several platforms, with a preview for each, and other words where one needs them
- Photos, videos, GIFs, PDFs, Reels, Stories, YouTube Shorts, LinkedIn carousels, and threads
- Link previews, polls, tags, collaborators, playlists, alt text, first comments, covers and saved texts
- Tapal checks each platform's limits before you schedule, and converts pictures only where a platform needs it

**Plan**

- Your week or month at a glance. Drag a post to another day
- A line that always says in plain words what goes out next, and what needs you
- Ideas: posts that belong together, to schedule, move or copy at once
- Import a whole month from [folders on your computer](GUIDE.md#importing-from-folders)
- Let [your own AI app](#plan-with-your-ai-app) write and schedule posts

**Follow up**

- [How each post did](GUIDE.md#how-your-posts-did): views, likes, comments, shares and saves, as each platform tells them
- [Alerts on your phone](GUIDE.md#getting-alerts-on-your-phone) when a post fails or a login is about to end, and reminders to answer comments
- A list of everything that went out, for Excel or Google Sheets

**Avoid mistakes**

- Tapal never sends a post again when it is unsure whether it went out. It asks you to look first
- Nothing can be scheduled in the past, and a post more than an hour late is held back
- It warns you when the same text already went out on a platform, or is planned there
- Drafts save themselves

It works on Windows, macOS and Linux, in light and dark mode, and [on your phone](GUIDE.md#tapal-on-your-home-screen). It is made for one person, with one password.

### What you can post where

| Platform | What Tapal posts there | Good to know |
|---|---|---|
| **Facebook Page** | Text, link previews, photos, videos, Reels, Stories | Pages only, not personal profiles |
| **Instagram** | Photos, videos, carousels, Reels, Stories | Needs a Business or Creator account, and an address where Instagram can fetch your files |
| **Threads** | Text, polls, photos, videos, threads of several posts | Needs such an address too, for photos and videos |
| **X** | Text, photos, videos, GIFs. Threads of several posts only if you post yourself | Free if you press **Post** yourself |
| **YouTube** | One video with a title, text and cover. Public, unlisted or private | Upright or square videos of up to 3 minutes become Shorts |
| **LinkedIn profile** | Text, link previews, polls, photos, videos, PDFs, swipe carousels | You need a LinkedIn Page to make the app |
| **LinkedIn Page** | The same as the profile | LinkedIn has to approve your app first |

For each platform, you make your own app there and give Tapal its keys. The [guide](GUIDE.md#posting-for-real) goes through it step by step, and says what each one costs. The [limits](GUIDE.md#what-each-platform-takes) for texts and files are there too.

**X, for free or by itself.** Tapal can open X with your text filled in, and you schedule it there or press **Post**. That is free. Or Tapal posts there by itself, which X charges for, with a monthly limit that you set. [The guide compares the two](GUIDE.md#preparing-x).

**YouTube, on time.** Tapal uploads your video as private up to an hour early, and makes it visible at the time you picked. [The guide](GUIDE.md#preparing-youtube) shows how to connect your channel.

### Plan with your AI app

Ask an AI app that you already use, in your own words: "Write three posts about our spring menu for next week, and schedule them at 9:00." Tapal is an **MCP server**, so it needs no AI key, and has no AI of its own.

| The app can | It cannot |
|---|---|
| See your posts and how they did | Delete posts, or post right away |
| Write and change drafts | Reach your accounts, keys and settings |
| Schedule and stop posts, at least 10 minutes ahead | Schedule YouTube videos: you press **Schedule** |
| Add files, if it can run commands | Change anything but drafts, if you switch on **Only drafts** |

It is off until you open **Settings** and choose **Connect an AI app**. Apps that accept only an OAuth login do not work yet. [The guide](GUIDE.md#planning-with-an-ai-app) shows each step.

## Install

### Choose where it runs

A post goes out only while Tapal is running. On a machine that is always on, you never have to think about that.

| Where | Good if you | You need |
|---|---|---|
| [Your computer](#install-it-on-your-computer) | want to try it, or your computer is on when posts are due | Windows, macOS or Linux |
| [Dokploy](#run-it-on-dokploy) | want Tapal at your own web address | A Dokploy server, and an address that leads to it |
| [A server](#run-it-on-a-server) | want it at home, for example in Proxmox | Debian or Ubuntu |

Any browser from 2023 or later works: Chrome or Edge 105, Firefox 121, or Safari 16.4 and newer.

**Only ever run one copy** with the same accounts and posts. Two could send a post twice.

### Install it on your computer

Today, build it as in the [quick start](#quick-start). You need no account with us and no domain.

- **Leave the window open.** Tapal runs in it. To stop Tapal, press `Ctrl+C` there. Your posts are kept.
- **To start it again,** double-click `tapal` again, or run `./tapal`. Everything it keeps is in the `tapal` folder.
- **Tapal has to be running when a post is due.** If your computer sleeps or is switched off at that time, the post waits. More than an hour late, it is marked as missed instead of being sent. For a schedule you can rely on, use a machine that is always on.

#### Start it by itself

Tapal then starts each time you log in to your computer. The computer still has to stay awake.

**On Windows**

1. Right-click `tapal` in its folder and choose **Create shortcut**. On Windows 11, choose **Show more options** first.
2. Right-click the **Start** button, choose **Run**, type `shell:startup` and press Enter. A folder opens.
3. Move the shortcut into it. To undo this, delete it there.

**On a Mac**

1. Start Tapal once by hand, as above.
2. Open **System Settings**, **General**, **Login Items & Extensions**.
3. Use the add button below the list of items that open at login, and pick `tapal` in its folder.

#### Download it instead

This is the easiest way, and needs no other programs, but it works only **from the first release on**. Until then, these links lead nowhere.

<details>
<summary><b>Windows</b></summary>

1. **Download** [tapal-windows-amd64.zip](https://github.com/bhupendpatil/tapal/releases/latest/download/tapal-windows-amd64.zip). Only for a computer with an ARM processor, such as a Snapdragon laptop, take [tapal-windows-arm64.zip](https://github.com/bhupendpatil/tapal/releases/latest/download/tapal-windows-arm64.zip).
2. **Unpack it.** Right-click the zip and choose **Extract All**. Do not start Tapal from inside the zip. The new folder has a folder named `tapal` in it.
3. **Move that `tapal` folder** to a place where it can stay, such as `C:\Users\<your name>`. Your posts will be kept in it. Do not use a folder that OneDrive syncs.
4. **Double-click `tapal`** in that folder. Windows does not know Tapal, because it is not signed. If it shows a blue warning, choose **More info**, then **Run anyway**.
5. **Choose a password** in the black window that opens, and press Enter.
6. **Open <http://localhost:8080>** in your browser and log in.

If Windows blocks Tapal without a way to go on, **Smart App Control** is on. It cannot make an exception for one program. You can turn it off under **Windows Security**, **App & browser control**, but that lowers the protection of the whole computer. Running Tapal [on a server](#run-it-on-a-server) avoids this.

</details>

<details>
<summary><b>Mac</b></summary>

1. **Download** [tapal-macos-arm64.zip](https://github.com/bhupendpatil/tapal/releases/latest/download/tapal-macos-arm64.zip) for a Mac with an Apple chip, or [tapal-macos-amd64.zip](https://github.com/bhupendpatil/tapal/releases/latest/download/tapal-macos-amd64.zip) for one with an Intel processor. The Apple menu, **About This Mac**, says which one you have.
2. **Unpack it** with a double-click, if your browser has not done that already.
3. **Move the `tapal` folder** that comes out to your home folder. In Finder, **Go**, **Home** opens it. Your posts will be kept in it. Do not use a folder that iCloud syncs.
4. **Double-click `tapal`** in that folder. Your Mac says that it cannot check Tapal, because it is not registered with Apple. Choose **Done**, not **Move to Trash**.
5. **Allow it.** Open **System Settings**, **Privacy & Security**, scroll down and choose **Open Anyway**. The button is there for about an hour after step 4. Confirm it, with your Mac's password if it asks.
6. **Choose a password** for Tapal in the window that opens, and press Enter.
7. **Open <http://localhost:8080>** in your browser and log in.

</details>

<details>
<summary><b>Linux</b></summary>

On a PC. For ARM, replace `amd64` with `arm64`.

```sh
cd ~
curl -fLO https://github.com/bhupendpatil/tapal/releases/latest/download/tapal-linux-amd64.tar.gz
tar -xzf tapal-linux-amd64.tar.gz
cd tapal
./tapal
```

Choose a password, then open <http://localhost:8080> and log in.

</details>

<details>
<summary><b>Check a download</b></summary>

Only if you want to be sure that a file is whole and the one that was published. Print its checksum:

- **Windows,** in PowerShell: `Get-FileHash $HOME\Downloads\tapal-windows-amd64.zip`
- **Mac,** in Terminal: `shasum -a 256 ~/Downloads/tapal-macos-arm64.zip`. If the zip is gone, your browser may have moved it to the Trash after unpacking it.
- **Linux:** `sha256sum tapal-linux-amd64.tar.gz`

Then open [checksums.txt](https://github.com/bhupendpatil/tapal/releases/latest/download/checksums.txt). The line with the name of your file has to show the same letters and digits. Capital letters make no difference.

</details>

### Run it on Dokploy

[Dokploy](https://dokploy.com) builds Tapal from `docker-compose.yml`. You need one address that leads to your Dokploy server, for example `tapal.example.com`.

1. In a project, create a **Compose** service of the type **Docker Compose**, and choose this repository, or your own copy of it, with the branch `master` and the path `./docker-compose.yml`.
2. Put your settings under **Environment**, as in [Settings](#settings), with the keys of [your platforms](#connect-your-platforms). If there is a switch **Create .env file**, turn it on. These matter most:
   - `TAPAL_PASSWORD`: a long one, as the page is on the internet. No `$`, quotes or backslashes.
   - `TAPAL_MOCK`: `false` posts for real, `true` only practises. To change it later, give `TAPAL_DATA_DIR` another folder too, such as `./data-live`. It starts empty, so drafts and settings stay behind in the old one.
   - `TAPAL_BASE_URL=https://tapal.example.com`. Leave `TAPAL_MEDIA_URL` empty: Instagram and Threads then fetch your files under `/files` of the same address. Only what is being fetched right now is there, each under a long random name
3. Under **Domains**, add the address for the service `app`, with HTTPS and the container port `8080`.
4. Deploy. `https://tapal.example.com/files/` says **This address works.** Then log in at `https://tapal.example.com`, open **Settings** and choose **Check setup**.

**Keep only one copy.** Never run two with the same accounts and posts, and do not raise the number of replicas: a post could go out twice.

**Your data** is in the volume `tapal-data` and stays when you deploy again. Do not use **Deploy with fresh volumes**, which deletes it. For a backup, run `tapal backup my-backup.zip` in the terminal of the service. It lands in the same volume, so copy it to another machine. [Restore](#restore) and [Update](#update) have steps for Dokploy too.

**Space:** plan for the files of all posts that are still to come, plus the same again for each backup you leave there. Tapal deletes a file a day after every post with it has gone out.

**Large videos:** if an upload stops after a minute, or a file over 100 MB is refused, [the guide](GUIDE.md#when-something-goes-wrong) says what to change.

**Docker without Dokploy:** the compose file opens no port on the machine. Put your own proxy with HTTPS in front of the service `app`, port `8080`.

### Run it on a server

For Debian or Ubuntu with systemd, including a Proxmox container (CT). Do all of this on the server, as root. In Proxmox, open the container and choose **Console**.

**Before the first release,** there is nothing to download in step 1. On a computer with Go, run `go run ./release` in the folder of Tapal, copy `tapal-linux-amd64.tar.gz` (or `arm64`) from its `dist` folder to `/root` on the server, unpack it there with `tar -xzf`, and go on with step 2.

**1. Download and unpack it.** First two small tools, if they are not there yet:

```sh
apt update && apt install -y curl nano
```

When that has finished:

```sh
cd /root
file=tapal-linux-$(dpkg --print-architecture).tar.gz
curl -fLO https://github.com/bhupendpatil/tapal/releases/latest/download/$file
curl -fLO https://github.com/bhupendpatil/tapal/releases/latest/download/checksums.txt
sha256sum -c --ignore-missing checksums.txt
tar -xzf $file
```

The check has to say `OK` after the name of the file.

**2. Put the files in their places.** The third line lets other devices on your network reach Tapal, and the fourth makes the key that locks your platform logins.

```sh
install -m 755 tapal/tapal /usr/local/bin/tapal
install -m 600 tapal/.env.example /etc/tapal.env
sed -i 's|^TAPAL_ADDR=.*|TAPAL_ADDR=0.0.0.0:8080|' /etc/tapal.env
sed -i "s|^TAPAL_SECRET_KEY=.*|$(tapal key)|" /etc/tapal.env
install -m 644 tapal/tapal.service /etc/systemd/system/tapal.service
useradd --system --shell /usr/sbin/nologin tapal
```

Only do this the first time: it replaces the settings in `/etc/tapal.env`.

**3. Choose a password.** Open the settings:

```sh
nano /etc/tapal.env
```

Type a password after `TAPAL_PASSWORD=`, with at least 8 characters and without quotes or backslashes. Save with `Ctrl+O` and Enter, and close with `Ctrl+X`.

**4. Start it,** now and each time the server starts. This can take two minutes if the server waits for its network:

```sh
systemctl daemon-reload
systemctl enable --now tapal
```

**5. Open `http://<the server's address>:8080`.** `hostname -I` prints the address. If the page does not open, `journalctl -u tapal` says why. Your phone, on the same Wi-Fi, opens the same address, and can [keep Tapal on its home screen](GUIDE.md#tapal-on-your-home-screen).

**Keep it on your home network.** Do not open port 8080 to the internet: the connection is not encrypted. To reach Tapal from outside, use a private network such as Tailscale or WireGuard.

## Connect your platforms

For each platform, you make your own app there and give Tapal its keys. The guide goes through it step by step, and says what each one costs. You need only the platforms you use.

| Platform | Lines in `.env` | Steps |
|---|---|---|
| Facebook Page and Instagram | `META_APP_ID`, `META_SYSTEM_USER_TOKEN` | [Facebook](GUIDE.md#preparing-facebook), then [Instagram](GUIDE.md#preparing-instagram) |
| Threads | `THREADS_APP_ID`, `THREADS_APP_SECRET`. Also `THREADS_RESULTS=yes` to see how posts did, once your app has the permission for it | [Threads](GUIDE.md#preparing-threads) |
| X, posted by Tapal | `X_CLIENT_ID`, `X_CLIENT_SECRET` | [X](GUIDE.md#preparing-x) |
| X, posted by you | None, and it is free | [X](GUIDE.md#preparing-x) |
| YouTube | `YOUTUBE_CLIENT_ID`, `YOUTUBE_CLIENT_SECRET` | [YouTube](GUIDE.md#preparing-youtube) |
| LinkedIn profile | `LINKEDIN_CLIENT_ID`, `LINKEDIN_CLIENT_SECRET` | [LinkedIn](GUIDE.md#preparing-linkedin) |
| LinkedIn Page | `LINKEDIN_PAGE_CLIENT_ID`, `LINKEDIN_PAGE_CLIENT_SECRET`, from a second app | [LinkedIn Page](GUIDE.md#preparing-a-linkedin-page) |

Then:

1. Set `TAPAL_MOCK=false` and `TAPAL_DATA_DIR=./data-live`, and restart Tapal. Your real posts are kept apart from the practice ones.
2. Open **Accounts** in Tapal and connect each platform.
3. Open **Settings** and choose **Check setup**. It tests your keys and logins.

Instagram, and Threads with pictures, also need [a public address for files](GUIDE.md#a-public-address-for-files). On Dokploy, you already have it.

## Settings

All settings are in one text file, `.env`. Everyone who runs Tapal has their own.

- **On your own computer,** Tapal makes the file when you choose your password.
- **On Dokploy or another server,** start with these lines. Leave out the last one if your server has no `https://` address:

  ```sh
  TAPAL_PASSWORD=
  TAPAL_MOCK=true
  TAPAL_BASE_URL=https://tapal.example.com
  ```

### Settings in `.env`

`.env` is a text file in the `tapal` folder. To change it:

- **Windows:** right-click it, choose **Open with** and pick **Notepad**.
- **Mac:** Finder hides files that start with a dot. Open **Terminal** and run `open -e ~/tapal/.env`, if the folder is in your home folder.
- **Server:** the file is `/etc/tapal.env`. Run `nano /etc/tapal.env`
- **Dokploy:** there is no file to open. Change the lines under **Environment**, then deploy again

Save it as UTF-8, which Notepad does by itself, then restart Tapal: stop it with `Ctrl+C` and start it again, or run `systemctl restart tapal` on a server. Never share this file or add it to Git.

#### The basics

| Name | What it does |
|---|---|
| `TAPAL_PASSWORD` | Your password, at least 8 characters. Changing it logs every device out |
| `TAPAL_MOCK` | `true` is practice mode. `false` [posts for real](GUIDE.md#posting-for-real), and needs its own `TAPAL_DATA_DIR` |
| `TAPAL_ADDR` | `127.0.0.1:8080` for this computer only, `0.0.0.0:8080` for your network. Change `8080` if another program uses it |
| `TAPAL_DATA_DIR` | Where posts and files are kept. Normally `./data` |
| `TAPAL_SECRET_KEY` | Locks your platform logins. Tapal fills it in at the first start. If it is empty, Tapal uses a key of its own in `secret.key` in the data folder. Keep it with your backups: without it, you connect your accounts again |

#### Only if you need them

| Name | What it does |
|---|---|
| `TAPAL_BASE_URL` | Only for a server with its own `https://` address: that address, for example `https://tapal.example.ts.net`. Platforms send you back there after you log in. If you change it, change the return address in your apps at Threads, X, YouTube and LinkedIn too |
| `TAPAL_MEDIA_URL`, `TAPAL_MEDIA_ADDR` | The public address where Instagram and Threads fetch your files, and where Tapal waits for it. Leave them as they are if the internet reaches Tapal itself at `TAPAL_BASE_URL`: that address is then used. Otherwise the [guide](GUIDE.md#a-public-address-for-files) shows how to make one |
| `TAPAL_ALERT_URL` | Where Tapal sends a message when a post fails or a login ends. Empty is off. The [guide](GUIDE.md#getting-alerts-on-your-phone) shows how |

The keys of each platform are under [Connect your platforms](#connect-your-platforms). [.env.example](.env.example) has every line, ready to fill in.

### The secret key

`TAPAL_SECRET_KEY` locks your platform logins. Without it, Tapal makes one at the first start and keeps it in its data folder, in the file `secret.key`. Someone who copies that whole folder then has your logins and their key. To keep the two apart, make the key yourself before you connect an account: run `openssl rand -hex 32`, and put the result after `TAPAL_SECRET_KEY=`. If you have Tapal on a computer, `tapal key` prints the whole line.

**Keep it safe.** Never share it or add it to Git, and keep a copy with your backups, also of `secret.key` if you have that file: it is not in a backup. If the key is lost or changed, your posts are still there, but you have to connect your accounts again.

## Look after your posts

### Back up

A backup is one zip with your posts and files. Tapal can keep running.

1. Open a second window in the `tapal` folder. On Windows, right-click an empty spot in the folder and choose **Open in Terminal**. On Windows 10, hold Shift while you right-click, and choose **Open PowerShell window here**. On a Mac, open **Terminal** and run `cd ~/tapal`
2. Run this. On Windows, use `.\tapal.exe` instead of `./tapal`, here and below.

```sh
./tapal backup my-backup.zip
```

The zip is then in the `tapal` folder. On a server, as root:

```sh
cd /var/lib/tapal && runuser -u tapal -- env TAPAL_DATA_DIR=./data tapal backup my-backup.zip
```

If you changed `TAPAL_DATA_DIR`, for example to `./data-live`, put that folder in this command and the ones below. Tapal says which folder it saved.

Each backup needs a new file name. Keep it on another machine, together with a copy of your `.env`, and of `secret.key` if your data folder has one. Neither is inside, because they open your logins.

### Restore

1. Stop Tapal.
2. Rename your data folder, for example from `data` to `data-old`. Tapal never restores over existing posts.
3. Run `./tapal restore my-backup.zip`. Only if nothing has been posted since the backup, add `keep-schedule` at the end, and what was scheduled stays scheduled.
4. If the old data folder has a file `secret.key`, copy it into the new one.
5. Start Tapal. Without `keep-schedule`, posts still to come are now drafts, so nothing goes out twice. Schedule them again, and look at anything marked **Check this**.

If you post to X, Tapal has forgotten what it cost since the backup. Compare with the console of X, and lower your limit in **Settings** for the rest of the month.

On a server, as root, with the zip in `/var/lib/tapal`:

```sh
systemctl stop tapal
cd /var/lib/tapal
mv data data-old
chown tapal my-backup.zip
runuser -u tapal -- env TAPAL_DATA_DIR=./data tapal restore my-backup.zip
[ -f data-old/secret.key ] && cp -p data-old/secret.key data/
systemctl start tapal
```

On Dokploy, restore into a new folder beside the old one. With the zip in the volume, run this in the terminal of the service:

```sh
TAPAL_DATA_DIR=./data-new tapal restore my-backup.zip
```

If your old data folder, such as `data`, has a `secret.key`, also run `cp -p data/secret.key data-new/`. Then put `TAPAL_DATA_DIR=./data-new` under **Environment** and deploy again.

### Update

**On your computer**

1. Make a [backup](#back-up) and copy it out of the `tapal` folder. Then stop Tapal.
2. Download the new version and unpack it, but leave the new folder in your downloads. **Never replace your old `tapal` folder with it: your posts are in the old one.**
3. Move only the program, `tapal` or `tapal.exe`, from the new folder into your old one, and let it replace the old program. Your posts and `.env` stay where they are.
4. Start Tapal from your old folder. It updates your data by itself. Windows or your Mac may ask again whether you trust it.

If Tapal asks you to choose a password again, you started it from the new folder. Your posts are safe in the old one.

**If you built it yourself,** run `git pull` and `go build .` in step 2 and 3 instead.

**On a server,** make a backup, download and unpack as in step 1 of [Run it on a server](#run-it-on-a-server), then:

```sh
install -m 755 tapal/tapal /usr/local/bin/tapal
systemctl restart tapal
```

**On Dokploy,** make a backup, then choose **Deploy**. It builds the newest version, and your data stays.

An older Tapal cannot open data from a newer one, so keep that backup until you are happy.

### Commands

| Command | What it does |
|---|---|
| `tapal` | Starts Tapal |
| `tapal version` | Prints the version |
| `tapal key` | Prints a new line for `TAPAL_SECRET_KEY` |
| `tapal backup my-backup.zip` | Saves your posts and files |
| `tapal restore my-backup.zip` | Brings them back, with posts still to come as drafts. With `keep-schedule` at the end, they stay scheduled |

## Security and privacy

- **Your posts and files stay on your machine.** There is no account with us and no tracking. Tapal talks only to the platforms you connect, and to the address for alerts, if you set one.
- **Logins of your platforms are encrypted** with the [secret key](#the-secret-key). The keys in `.env` are not, so never share that file or add it to Git.
- **Everything needs your password,** except the login page, the guide, Tapal's own icons and scripts, and the files that a platform is fetching right now, each under a long random name.
- **Your AI app has a key of its own,** which opens nothing else. **Settings** shows when it was last used, and you can replace it or turn it off at once. What the app reads goes to the company that runs it.
- **On the internet, use HTTPS** and a long password. Without HTTPS, keep Tapal in your home network.

**Found a security problem?** Please do not describe it in a public issue. Open an issue that only asks for a private way to report it.

## For developers

### The code

Go, SQLite, and plain HTML, CSS and JavaScript. No build step for the page, and everything ends up in one program.

| Where | What is in it |
|---|---|
| `main.go`, `first.go` | Starting up, the first start, `.env`, commands |
| `internal/post/` | What a post is, and what every platform has to offer (`Publisher`) |
| `internal/store/` | The database: posts, ideas, accounts with their encrypted logins, files, upgrades, backup and restore |
| `internal/media/` | What each platform accepts, converting pictures, reading videos, making LinkedIn carousels |
| `internal/schedule/` | Getting posts ready, sending what is due, checking unclear answers, and the practice platform |
| `internal/meta/`, `internal/linkedin/`, `internal/x/`, `internal/youtube/` | Connecting to a platform, and posting there. `meta` has everything from Meta, because it all works alike |
| `internal/public/` | Handing files to platforms that fetch them. Nothing else in Tapal opens without a login |
| `internal/alert/` | Sending alerts to ntfy, Discord, Slack or any web address |
| `internal/folder/` | Reading ideas from folders |
| `internal/web/` | The web server: login, every request from the page, and AI apps (`mcp.go`) |
| `internal/web/static/` | The page. `js/` has one file for each part of it, and `index.html` loads them in order. `app/` has the icons, and the manifest that lets a phone install Tapal |
| `internal/testkit/` | What the tests share: a pretend platform, a clock, test pictures |
| `docs/api/` | What each platform's API allows, with sources |
| `Dockerfile`, `docker-compose.yml` | Running Tapal in a container, such as on Dokploy |
| `deploy/` | The service file for a server |
| `release/`, `.github/workflows/` | Making the downloads, and the tests that GitHub runs on Windows, macOS and Linux |

Tests sit next to the code: `posts.go` has `posts_test.go`.

### Help and changes

**Found a problem?** Open an issue with what you did, what happened, what you expected, and what `tapal version` prints. Leave out passwords and keys.

**Changing the code?**

1. Run it with `go run .` and open <http://localhost:8080>. It asks for a password the first time. Practice mode never posts anything.
2. Read the part of [PLAN.md](PLAN.md) about what you are changing. It explains the reasons behind the rules.
3. Add a test for new behaviour, then run `gofmt -l .`, `go vet ./...` and `go test ./...`. They should all pass, and `gofmt` should list nothing.
4. If you change what the user sees, change [GUIDE.md](GUIDE.md) too. It is also the guide page inside Tapal.

## License

[AGPL-3.0](LICENSE)
