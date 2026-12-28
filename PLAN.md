# Tapal plan

Last updated: 2026-12-29. Phases 1 to 6 are built, and YouTube of phase 7. Real tests are under way. API facts, with a source for each, are in `docs/api/`. Items marked **(test)** are not settled by the platforms' docs and must be tried with a real account before the feature is promised.

## 1. What it is

A small, fast, self-hosted social post scheduler for one person who does their own marketing. One binary, one data folder, one `.env` file.

- Written in Go. Runs on Windows, macOS and Linux (x86 and ARM). Main target: a Proxmox CT.
- Licence: AGPL-3.0.
- **Not included:** an AI of its own, inbox, teams, reports beyond how each post did, image or video editors, a hosted service.

### Goal

The fastest, easiest and most reliable scheduler for one person. Not the one with the most features or platforms.

| Goal | Test |
|---|---|
| Fast | The speed targets below |
| Easy | A new user schedules their first mock post within 2 minutes, without a guide |
| Reliable | Stopping Tapal at any point while publishing never causes a double post |

### Speed targets

Targets, not measurements. Automated tests check them from phase 1.

| What | Target |
|---|---|
| Memory when idle | under 50 MB |
| Start-up | under 1 second |
| Page response, with 1,000 posts stored | under 100 ms |
| Starting a due post | within 5 seconds of its time |

How long publishing takes after that depends on the platform.

## 2. Platforms

| Platform | Posts to | Media | Catch |
|---|---|---|---|
| Facebook | Pages | Text, link, 1 or more photos, video, Reels, Stories | No personal profiles |
| Instagram | Business and Creator accounts | Image, carousel, Reel, Story | Images must be JPEG at a public URL |
| Threads | Own profile | Text, image, video, carousel (2 to 20), chains | All media at a public URL. Text alone needs no public URL |
| LinkedIn profile | Own profile | Text, link card, 1 to 20 images, video, PDF, poll | Log in again every 60 days. Posts cannot be looked up afterwards |
| LinkedIn Page | Company Page | Same as the profile | A separate app, approved by LinkedIn, for registered organisations only |
| X | Own account | Text, up to 20 photos **(test)**, GIF, video, poll, chains | $0.015 per post, $0.20 with a link, $0.005 per alt text |
| YouTube | Own channel | One video, Shorts by their shape | A title is required. An app left in "Testing" at Google loses its login after 7 days |

### Limits checked before scheduling

The server checks these, not only the browser, because folder import and the API skip the browser. `internal/media/limits.go` holds them, and `testdata/lengths.json` beside it keeps the text counting of the page and the server the same.

| | Text | Images | Video | Other |
|---|---|---|---|---|
| Facebook | 63,206 (not in the API docs) | 10 **(test)** | Reels 3 to 90 s, 30 a day; Stories 3 to 60 s | |
| Instagram | 2,200, 30 hashtags | JPEG, 8 MB, 20 per carousel | see `docs/api/meta.md` | Needs media; the daily limit is read from Meta |
| Threads | 500; an emoji counts as its UTF-8 bytes; 5 links | JPEG or PNG, 8 MB | MP4 or MOV, 1 GB, 5 min, 1920 px wide, 23 to 60 fps | |
| LinkedIn | 3,000 UTF-16 units | JPG, PNG, GIF, 36 megapixels | MP4, 500 MB, 3 s to 30 min | PDF 100 MB, 300 pages, title required |
| X | 280 weighted; link 23, emoji 2; 25,000 with Premium | JPG, PNG, WebP, 5 MB; GIF 15 MB | MP4 or MOV, 512 MB, 20 min | 1 cashtag |

Pictures of the wrong type or size are not refused: just before uploading, Tapal sends a JPEG copy instead (`internal/media/picture.go`). A picture that fits is sent unchanged. One that cannot be read or has over 64 megapixels is refused when scheduling. So is an Instagram feed picture outside 4:5 to 1.91:1, because cropping is the user's choice. GIFs are refused where they would lose their motion: Facebook, Instagram and Threads.

Cards show a small copy of each picture, 640 pixels at most, made the first time someone looks and kept in `small/` beside `media/`. Backups leave these out. Text goes out packed, and an open page gets a short "not changed" when nothing is new (`internal/web/light.go`).

Not checked yet: frame rate, bit rate, edit lists, whether a video's index is at the front, PDF pages, and daily limits. X Premium's 25,000 characters are not built.

### Alt text

| Platform | Images | Video | Longest |
|---|---|---|---|
| Facebook | yes, each photo | no | not documented |
| Instagram | yes, each carousel image | no | 1,000 |
| Threads | yes, each carousel item | yes | 1,000 |
| LinkedIn | yes, each image | **(test)** | 4,086 |
| X | yes; GIF **(test)** | no | 1,000 |

Tapal allows 1,000 characters everywhere, and reminds the user when an image has none. No platform's API lets it be fixed after posting, so the reminder comes before scheduling.

## 3. Features

### Built around how marketing is really done

One idea becomes several posts: a PDF on LinkedIn in the morning, a carousel on Instagram in the evening, a shorter text on X. Most schedulers force one post, one time and one set of files onto every platform.

- **Idea:** a name that holds the posts made from one idea. Every post still stands alone, with its own time, files, text, first comment and accounts. An idea can be moved to another day as one: its posts keep their times of day.
- **Separate version:** one tap in the composer takes a platform out of the current post and gives it its own copy in the same idea. This replaces "Write different text", so there is one way to do it, not two.
- **Usual time** for each account and kind of post, such as LinkedIn 10:30 and Instagram Reels 13:30. New posts and separate versions start there.
- **Notes** on an idea, such as "check the source again that morning", shown before scheduling and on the day.
- **One card per idea per day** on the home screen, so a busy day stays short.
- **Schedule all** posts of an idea at once, after they have been looked through.
- **Kind of post:** post, Reel or Story, where Facebook and Instagram have them.
- **First comment** (Facebook, Instagram, LinkedIn) or **first reply** (Threads, X), sent right after the post. It has its own status. Stories have none.
- **Folder import:** drop in a folder with one subfolder per platform, each holding its files and a caption. A folder of such folders, such as a month, works too. Tapal makes one idea with its posts as **drafts** to look through. It never schedules by itself. Format in section 6.
- **After it is live:** a list of links to the live posts, and an optional reminder to answer comments.
- **Posted log:** what went out, where and when, with the idea's name, the kind of post and links, as a CSV file.

### Writing

- Live preview, character count and media checks for each platform
- Alt text for each image, with a reminder when it is missing
- Autosave
- Paste or drag in images, videos and PDFs; change their order
- Saved hashtag groups and signatures
- Duplicate a post or a whole idea
- Chains on X and Threads
- Warning when the same text was recently posted or is already scheduled. LinkedIn and X refuse exact repeats.

### Options per platform

Shown only when that platform is picked, behind "More options".

| Platform | Options |
|---|---|
| Instagram | Reel cover, show Reel in feed, AI label, paid label |
| Facebook | Reel title and cover, AI label on Reels and video Stories |
| Threads | Topic, who can reply, AI label |
| LinkedIn | Photos as a swipe carousel, PDF or carousel title (required), who can see it, no reshares, video cover |
| X | Who can reply, AI label, paid label |
| YouTube | Title (required), who can see it, made for kids, video cover, AI label, paid label |
| Later, if someone asks | LinkedIn video captions, Threads spoilers |

Left out: native drafts and native scheduling (Tapal does this), locations and tagging by ID (need lookups or review), GIF search, quote posts (X sells them only to enterprises), communities, ghost posts, reshares.

**LinkedIn carousel:** LinkedIn's API has no photo carousel for normal posts, so Tapal makes a PDF from the photos just before uploading. Every page has the shape of the first photo. LinkedIn does not document alt text for PDFs, so none is sent.

### Scheduling

- Exact time, usual time, or now, with a few seconds to undo
- Not built: the next free slot in a queue, and recurring posts
- Calendar with drag to reschedule, plus a list view

### Reliability

- No double posts after a crash
- Missed-post rule after downtime
- Alerts for failed posts and expiring logins, sent to a webhook address
- A warning **when scheduling** a post dated after the account's login ends, also with **Schedule all** and when moving a post or an idea

### Running it

- Setup checker for keys, redirect URLs, media link, logins and the age of the API version
- `tapal backup` and `tapal restore`
- X cost per post, **including the first reply**, and a monthly cap, kept in Tapal's own ledger because X's usage endpoint does not report spending
- Mock mode
- Not built: a small REST API for creating and listing posts

## 4. Screens and UI

The design is a user-approved mix of two drawings, "Desk" and "One at a time" (2026-12-27), in `internal/web/static/`: calm cream and white with dark brown, the logo's yellow only for small accents in light mode (the user found more too much), large plain sentences, rounded shapes, one colour per platform, large pictures. It replaces the Day Strip.

1. **Login**
2. **Menu:** on the left, with **New post** on top. It folds to its icons. On a phone it is a bar at the bottom.
3. **Calendar:** one sentence that says what goes out next, then what **needs you**, each with its button, then the week as seven columns with picture cards. Cards can be dragged to another day. **Month** shows small pictures and times.
4. **Composer:** a new post asks one question at a time: where, what, when. **Show everything at once** puts them on one page, and existing posts always open that way. Rare choices are behind **More options**. A bar at the bottom says in plain words where and when the post goes out. **Post now** asks first, and so does closing a planned post with unsaved changes.
5. **Posted:** what went out, today included, and the list to download
6. **Accounts:** one row for each, with what is connected. Disconnecting asks first.
7. **Settings:** usual times, time zone, alerts, saved texts, setup check, X limit. Every change is kept right away.

UI rules:

- Every error says what happened and how to fix it: "LinkedIn login expired. Reconnect", not "Error 401".
- Everything works on a phone, with a keyboard and with a screen reader. Dragging always has a non-drag alternative.
- Light and dark mode follow the system setting until the Light / Dark switch in the menu says otherwise. The choice is kept in that browser.
- Keyboard shortcuts for new post, save and schedule.
- Can be put on a phone's home screen like an app. iPhones with iOS 26 do this over plain http too; Chrome on Android gives it its own window only over https. No service worker: installing does not need one, and a cache could show old data.
- No loading screens: the page arrives with its posts already inside it.

## 5. How publishing works

Each post has one **target** per account, so Facebook can succeed while X fails.

| Status | Meaning |
|---|---|
| `scheduled` | Waiting for its time |
| `publishing` | Saved before the final request is sent |
| `published` | Done, with a link to the live post |
| `failed` | Definitely not posted; safe to retry |
| `unknown` | May have been posted; Tapal checks if it can, otherwise the user does |
| `missed` | More than 1 hour late; the user decides |

### Three steps

1. **Prepare**, from 1 hour before the time (10 minutes is too short for a large video): upload files, set alt text, create containers, wait for processing. Nothing is public yet, so this is safe to repeat. What the platform returns (container and media IDs, and when they expire) is saved on the target after every call. Prepare has its own state and error, so a slow upload is never called "missed". Every post has a revision number that goes up with each edit. A result from an older revision is thrown away, so old content can never go out. Chain parts after the first are prepared only once the part before them is live.
2. **Publish**, at the time: one request makes it public. `publishing` is saved first.
3. **First comment**, once the post is `published` and its ID is saved. Its own status: waiting, sending, done, failed or unknown. A comment problem never changes the post's status and never resends the post.

Only LinkedIn, X and Facebook's simple posts publish and create in one request. For Instagram and Threads the two are separate, which is what makes checking possible.

### When no clear answer comes back

Timeouts, dropped connections and every 5xx from the **publish** request become `unknown`, even where the platform's docs say to retry: they do not promise that nothing was posted.

| Platform | Can Tapal find out? |
|---|---|
| Threads, Instagram | Yes. Ask for the saved container's status. `PUBLISHED`: done. Expired or error: not posted. `FINISHED`: wait a minute, ask again, then publish **the same** container, never a new one |
| Facebook Reels and Stories | Yes, by the saved video or photo ID |
| Facebook text, link and photo posts | Look through the Page's recent posts. **(test)** Creating them hidden and then making them public would give the same safety as Instagram |
| X | Look through own recent posts, at most $0.005. Finding it proves it; not finding it proves nothing |
| LinkedIn Page | Look through the Page's recent posts |
| LinkedIn profile | **No.** LinkedIn does not let apps read them. The user checks |

- If Tapal restarts and finds a target in `publishing`, it becomes `unknown` and the same check runs. It is never resent blindly. The first check comes a minute after the attempt, and there are at most five.
- Only proof that a post is not there sends it again, up to three attempts in all. Any doubt goes to the user.
- After a restore nothing is checked or reused: what was prepared may have gone out since the backup.
- Mock mode has nothing to check, so there an unclear post always goes to the user.
- Each account is checked on its own. One answer never settles another platform.
- A refusal as a "duplicate" does not prove that this post went out: it may match last week's. LinkedIn names the post it matches, so Tapal looks at that; for X it looks it up or stays `unknown`.
- A LinkedIn profile post is shown as "accepted by LinkedIn" with a link, because LinkedIn can still fail it later and does not let Tapal see that.
- Instagram can publish a post without its caption or tags (`config_issue`). That is `published`, with a warning.
- X gets an `Idempotency-Key` with each part, but Tapal never relies on it, since X may ignore it.

### Rules

- Automatic retries happen only when the platform clearly did not accept the post, such as a rate limit. Three tries, spaced as the platform asks. A daily limit waits for its reset instead of using up tries.
- A login that has ended is `failed` with "Reconnect", without retries.
- Chains record each published part, and those parts are locked. A chain that stops halfway is `failed` or `missed`, shown as "Partly posted", and a retry continues from the next part.
- What really went out (text, files, comment, time) is kept on the target, so later edits never rewrite history.
- A post or a retry more than 1 hour late is `missed`, except when it was waiting for a daily limit.
- Error text is cleaned of addresses before it is saved, shown or sent, because some platforms put logins in them.
- Data made in mock mode is never used for real posting.
- Logins are refreshed well before a post is due, one refresh at a time per account. X and its single-use refresh tokens make this necessary.
- X posts that would exceed the monthly cap are stopped and reported. Costs are kept in a list that edits and deletes cannot shorten.
- **Nothing is scheduled in the past.** The server refuses it, whichever way the post arrives: composer, drag, "schedule all", folder import or API. An imported post whose time has passed stays a draft until it gets a new time. "Schedule all" skips such posts and says which.
- **Post now** waits a few seconds on the server before publishing, so undo works even if the browser is closed.
- Times are stored in UTC. Usual times, queues and recurring posts use the time zone in Settings, so daylight saving changes do not move them. The calendar itself shows the computer's own time, and the composer says so when the two differ.

## 6. Media

- Files are stored on disk and streamed, never loaded whole into memory.
- Go's own library cannot read WebP or resize images, so `golang.org/x/image` is the one extra dependency. Picture size is checked before a picture is opened, so a small file cannot fill the memory. PDF pages and most video details are not checked.
- Images are sent unchanged when they already fit. They are converted to JPEG or resized only when a platform needs it, such as PNG for Instagram.
- Video is checked but not converted. Unsupported files are refused with the reason.
- **Sent directly:** Facebook, LinkedIn, X.
- **Through a public link:** Instagram images and all Threads media, from the first container request until processing has finished. Instagram video can be uploaded directly with Meta's business login; otherwise it uses the link too.

### Folder import

```
2027-01-15-spring-menu/        date and name of the idea
  linkedin/       caption.md  menu.pdf
  linkedin-page/  caption.md  menu.pdf
  instagram/      caption.md  slide-01.png  slide-02.png
  x/              caption.md  cover.png
```

The first version of these rules was tried on a real month of 131 platform folders and got only 36 right. These rules answer what went wrong, and that month stays the test. `internal/folder` reads folders this way, and Import adds the chosen ideas as drafts.

- **Folders:** `facebook`, `instagram`, `threads`, `linkedin`, `linkedin-page`, `x`, `youtube`. Others are listed as ignored.
- **Caption:** the first block of quoted lines (`>`), including empty lines inside it. Without quotes, everything before the first heading.
- **Company page:** a heading that starts with "Company page" starts a separate LinkedIn Page post with the same files. With no caption before that heading, there is no profile post. The two are never joined.
- **First comment or reply:** any bold label containing "comment" or "reply".
- **Alt text:** a list with one entry per file, or a paragraph. The first full version is used, not a short one. A Threads video without its own uses the one written for the same film elsewhere.
- **Files:** in name order, with `cover` first. Beside a video, `cover` is the video's cover instead.
- **Stories:** made only when the folder holds nothing but `story` files. A `story` file beside others is listed as left out.
- **Reels:** a lone video on Facebook or Instagram. Elsewhere it is a normal video.
- **Time:** a `When:` line in the caption, else the platform's row in a `Time | Platform` table in `post.md`, else the usual time on the folder's date.
- **PDF title and Threads topic:** `Title:` and `Topic tag:`.
- **Notes:** a "Before posting" section in `post.md`.
- Each imported post has one account. Everything Tapal did not use or was unsure about is listed after the import.

## 7. Data

SQLite in the data folder, with media beside it. This is the target; `internal/store/schema.go` holds what exists today.

| Table | Holds |
|---|---|
| `accounts` | platform, name, platform ID, encrypted tokens, expiry, scopes, usual time |
| `ideas` | name, notes, the folder it was imported from, the last day its notes were told |
| `posts` | idea, text, texts of the later chain parts, first comment, options, scheduled time, draft flag, revision |
| `post_media` | post, chain part, file, order, role (attachment or cover), alt text. One place, so cleaning up can never delete a cover |
| `targets` | post, account, kind (post, Reel, Story), status, error, tries, platform's post ID, link, prepare state and IDs, attempt time, comment status, copy of what was sent (for a chain, as far as it is out), whether its reminder was sent |
| `costs` | X charges by date; only ever added to |
| `media` | random file name, original name, type, size, width, height, length |
| `slots` | account, weekday, time |
| `snippets` | saved texts: a unique name, and hashtags, an address or a signature |
| `settings` | mock or live, time zone, X cap, since when each reminder is on |
| `sessions` | hashed login session, expiry |

Accounts have real IDs, so two accounts on one platform are possible later. Targets are changed in place, never deleted and made again. The `posts` table is never rebuilt, because that would delete its targets.

A restore holds posts still to come as drafts, because one that was moved after the backup may already have gone out. `keep-schedule` turns that off.

The database has a version number. A new Tapal upgrades older data on start; an old Tapal refuses newer data.

`tapal backup` works while Tapal is running and creates one zip of the database and media. It leaves out `.env`, which must be saved separately: without `TAPAL_SECRET_KEY` the tokens cannot be read and accounts must be reconnected.

## 8. Configuration (`.env`)

```
TAPAL_PASSWORD=
TAPAL_SECRET_KEY=            # encrypts tokens; 32 random bytes. Empty = Tapal makes its own, in secret.key in the data folder
TAPAL_ADDR=127.0.0.1:8080    # dashboard
TAPAL_MEDIA_ADDR=127.0.0.1:8081
TAPAL_BASE_URL=              # HTTPS address of the dashboard, used for logins
TAPAL_MEDIA_URL=             # public HTTPS address of the media port. Empty = TAPAL_BASE_URL/files, unless that is a private Tailscale address
TAPAL_DATA_DIR=./data
TAPAL_MOCK=true              # pretend to publish
TAPAL_ALERT_URL=             # where alerts go; a secret, so not in the database

META_SYSTEM_USER_TOKEN=      # Facebook and Instagram, tried first; needs no login address
META_APP_ID=                 # uploads videos; also for the fallback, Facebook Login for Business
META_APP_SECRET=             # only for that fallback
THREADS_APP_ID=
THREADS_APP_SECRET=
LINKEDIN_CLIENT_ID=          # personal profile
LINKEDIN_CLIENT_SECRET=
LINKEDIN_PAGE_CLIENT_ID=     # company Page, must be a separate app
LINKEDIN_PAGE_CLIENT_SECRET=
X_CLIENT_ID=
X_CLIENT_SECRET=
YOUTUBE_CLIENT_ID=
YOUTUBE_CLIENT_SECRET=
```

Each user creates their own developer apps. A platform with empty keys is shown as "not set up".

## 9. Network and security

- Everything runs locally. **No domain is needed.**
- **Or one domain,** such as on Dokploy: Tapal then answers there, and hands out files under `/files` without a second address. Everything else needs the password.
- Two copies must never run on the same data. On one machine the port prevents that. In containers it does not, so there is one replica, and the old one stops first.
- **Two ports.** Tailscale Serve gives the dashboard on 443, private. Tailscale Funnel makes only the media port public, on 8443, for Instagram and Threads. Funnel opens a whole port, so the setup checker fails if the public address ever answers `/login`. Tailscale's pages disagree on whether Funnel works with its normal Mac app; on Linux it does.
- Media files have random names and are public only while a post using them is being prepared or published.
- Addresses for platform logins, which only the user's own browser visits:

  | Platform | On the same computer | On a CT |
  |---|---|---|
  | LinkedIn | `http://localhost:8080/connect/linkedin` (not `127.0.0.1`) | HTTPS through Tailscale Serve |
  | X | `http://127.0.0.1:8080` (not `localhost`) | HTTPS through Tailscale Serve |
  | YouTube | `http://localhost:8080/connect/youtube` | HTTPS through Tailscale Serve |
  | Threads | HTTPS only, so the user copies the address over | HTTPS through Tailscale Serve **(test)** |
  | Facebook, Instagram | None with a system user token; otherwise HTTPS | HTTPS through Tailscale Serve **(test)** |

  If none works, the user pastes the final address into Tapal, which reads it but never opens it. This is no use for X, whose codes last 30 seconds.
- Each login starts on the same address it returns to, because the browser keeps `localhost` and `127.0.0.1` apart.
- The login's `state` is kept on the server, works once, lasts 10 minutes and belongs to one session and one platform. Tapal shows the account's name after connecting, and a different account never replaces the connected one: it has to be disconnected first.
- Tapal refuses to start without a password. Without a key it makes one, but never beside logins that were locked with another. The key is not in a backup. Login attempts are rate limited.
- Forms are protected against cross-site requests, and platform logins check `state`.
- Tokens are encrypted with AES-GCM and never logged. Anyone with root on the CT can still read them.

## 10. Code

Go standard library plus `modernc.org/sqlite`. One HTML page with plain CSS and JS, embedded in the binary. Another dependency needs a strong reason.

The files that exist are listed in [CONTRIBUTING.md](CONTRIBUTING.md#the-code). Each has one job, and its tests sit next to it.

Each part has a folder of its own under `internal/`, so a platform cannot reach into the web page, and the page cannot reach into the scheduler. `internal/post` depends on nothing else in Tapal; everything else may use it.

Tests cover status changes, stopping at each publishing step, restart recovery, time zones, backup and restore, encryption, login, the speed targets, and each platform against a fake API server.

## 11. Phases

| Phase | Work | Done when |
|---|---|---|
| 0. Access (user) | Create the developer apps; run the tests in the checklist below | Each post is visible to people with no role on the app |
| 1. Core and UI | **Done:** home, composer, login, scheduler, autosave, uploads, previews, undo, duplicate, mock mode, backup, `systemd` unit, alt text, first comment, `README.md`, `GUIDE.md` as a page inside Tapal, automatic memory and start-up tests, and a browser-tab icon. The run in a Proxmox CT on 2026-12-24 passed. | The user has tried and approved the screens; mock posts publish on time in a CT and survive a restart; speed targets pass |
| 1b. Marketing core | Ideas, folder import and safer publishing, all in mock mode. **Done**, see the list below | A real month imports with every post right or listed as unsure; it goes out in mock mode; killing Tapal at each step never posts twice or shows something untrue |
| 2. Facebook and LinkedIn | Token encryption, account connection, all their media types, alt text, first comment, setup checker, alerts. LinkedIn Page once approved | Real scheduled posts appear on both; an ended login shows "Reconnect"; an alert arrives; a restore works |
| 3. Instagram and Threads | Public media port and Funnel guide, carousels, Reels, Stories, topics, first comment and reply, chains, token refresh | Every media type is posted for real |
| 4. X | Media, alt text, cost ledger and monthly cap; reply and chains only if the test passes | Real posts appear, and the cost shown matches the bill |
| 5. Workflow | Posted log, reminders, saved hashtags and signatures, duplicate warning, phone install. Then queue, recurring posts and API, if they are missed | Each works in mock mode and on one real platform |
| 6. First release | Builds for every OS, developer app guides for each platform, README and guide brought up to date | Someone else installs it using only the guide |
| 7. More | YouTube, link previews, polls, people on Instagram, playlists and results (all built), then others | Per platform |

**The whole app is built first, and real posts come last.** Until every platform and feature works against stand-in servers, Tapal stays in practice mode. The real tests of all platforms then happen together, with the phase 0 checklist. So "exit" steps in the table that need a real post wait for the end too. LinkedIn profiles, LinkedIn Pages, Facebook Pages, Instagram, Threads, X and YouTube are built and wait for their first real post.

### Phase 1b, in order

Done: ideas, one card per idea per day, idea notes, folder import, schedule all, nothing scheduled in the past, Reels and Stories, covers, PDF title, Threads topic, first comment or reply on every platform, X cost including the reply, storage groundwork (`post_media`, targets changed in place, revision numbers), the three publishing steps with checking, limits checked on the server, separate versions, moving or copying a whole idea, settings for the time zone and usual times, file order, LinkedIn carousels, editing an idea's name and notes, converting pictures only where a platform needs it.

Left: nothing.

### Phase 2, in order

1. **LinkedIn profile, built:** connecting, live mode with its own data folder, text with hashtags, pictures with alt text, PDFs, carousels, video, first comment, every documented refusal, warnings before the login ends. **Left:** the real tests 3 and 4 below, and one image post without any text, which some report LinkedIn refuses.
2. **Facebook Page, built:** connecting with a system user token, text, photos with alt text, video, Reels and Stories, covers, first comment, looking for a post after an unclear answer, the documented refusals. **Left, all needing a real Page:** whether a system user token may list Pages, upload a video and ask when it ends; one photo as `attached_media`; a cover on a Reel that is already out; a comment under a Reel.
3. **LinkedIn options, built:** who can see a post (profiles only), no reposts, video cover. **Left for the real tests:** whether LinkedIn shows the cover, and a first comment on a post that only connections can see, on which its pages say nothing.
4. **Setup check and alerts, built:** a button in Settings that tests keys, logins and the alert address and warns 60 days before the LinkedIn version ends; a daily look at every login, which also keeps an idle Meta app alive; one message for everything new that needs the user, without what the posts say; a warning on a Reel whose cover was refused.
5. **LinkedIn Page, built:** a second app with its own login, choosing between Pages, everything the profile has except connections only, waiting until files are ready, and looking for a post after an unclear answer. **Left:** LinkedIn's approval, applied for on 2026-12-23, and then a real Page. LinkedIn does not say whether its first tier (Development: 500 calls a day, 12 months) may make public posts, or whether it gives refresh tokens. If it does, they can replace connecting again every 60 days.

### Phase 3, in order

1. **Public address for files, built** (`internal/public`): a server of its own on `TAPAL_MEDIA_ADDR`, which knows only the files being fetched at that moment, under random names. Tested by the setup check, which also warns if the address opens the whole of Tapal.
2. **Instagram, built:** connecting with the token used for Facebook, pictures with alt text, carousels with pictures and videos, Reels with covers, Stories, first comment, the documented refusals. The container is finished before the post is due, and its status says for certain whether it was published, so nothing goes out twice. **Left, all needing a real account:** whether a system user token may post and upload videos directly, and whether it needs the Instagram account assigned to it; `instagram_business_account` asked for in one request with the list of Pages; pictures fetched through Funnel; whether its use case fits in one app with the one for Pages, and whether `ads_management` and `ads_read` are needed.
3. **Instagram options, built:** Reels tab only, AI label, paid partnership label. A direct upload takes neither the first nor the last, so those Reels go through the public address. Meta does not say whether a Story can have the labels, so Tapal refuses them there. **Left for the real tests:** the labels on a carousel, where the paid label is only documented for posts in general, and whether both show. Naming the sponsor (`branded_content_sponsor_ids`) comes if someone asks.
4. **Threads, built:** login through Threads' own page, renewed every week; text, pictures, videos and carousels with alt text, topics, who can reply, AI label, first reply, the documented refusals. The container says whether a post is out, and publishing it again returns the same post, so an unclear answer always gets settled. Threads sends nobody back to `localhost`, so without an https address the user copies the final address into Tapal. **Left, all needing a real account:** whether the app settings take `https://tapal.example/connect/threads`, whether a `*.ts.net` address works, how Hindi letters count, and whether Meta's settings add a `/` to the redirect URL, which has to match exactly. Its use case can be added to the app for Pages. From 2027-03-22 only public profiles of adults can use the Threads API.
5. **Chains, built for Threads:** a post in several parts, each with its own text and files, and a button that splits a long text. Every part goes through the same three steps as a post, so a part whose answer got lost is checked before anything else is sent. The parts that are out are locked on the server too. After a problem the user sends the rest or leaves it. X gets them in phase 4, if its test passes; `post.Chains` and `chains` in `base.js` decide who has them. **Left for the real test:** whether a part can follow the one before it within seconds.

### Phase 4, in order

1. **X, built:** connecting with a login that renews itself, text, up to 20 photos, GIF, video, alt text, who can reply, AI and paid labels, first reply, looking for a post after an unclear answer, the documented refusals. `127.0.0.1` works without https, `localhost` does not. **Left, all needing a real account:** a first reply under your own post, more than 4 photos, alt text on a GIF, whether X honours the `Idempotency-Key`, `tweet.fields` against `post.fields`, and whether the 6 months of a login start again at each renewal.
2. **Costs, built:** every charge is written down just before X is asked and taken back only if X certainly charged nothing; a monthly limit that starts at $5; the price while writing. **Left:** comparing with X's bill, above all what counts as a link and whether uploads are free.
3. **Chains on X:** the publisher can do them. `post.Chains` and `chains` in `base.js` say no until the real test of a two-part chain works.
4. **Premium texts** of up to 25,000 characters: not built.

### Phase 5, in order

1. **Phone install, built:** icons, a manifest, and steps for each browser in the guide. **Left:** trying it on a real iPhone and a real Android phone.
2. **Saved texts, built:** hashtags, an address or a signature under a name, put in at the cursor with two taps. One kind only, and nothing is added by itself. Posts hold plain text, so changing a saved text changes no post.
3. **Posted log, built:** a CSV file at `/log.csv`, made from each target's `sent` copy, so later edits do not change it. Chains that stopped halfway are in it. Deleting a post takes it out. Answering "Yes, it is there" now keeps a copy of what was sent too. **Left:** opening it once in the real Excel and Google Sheets.
4. **Duplicate warning, built:** same text, same platform, 30 days either way, with spaces and capitals evened out; of a chain, the first part. It never blocks. "Schedule all" schedules and then lists the repeats.
5. **Reminders, built:** two switches in Settings, both off at first. Answer comments: an hour after a post is out. Read your notes: at 9:00, or an hour before the first post if that is earlier. They go to the alert address, without post text, notes, idea names or links. Never sent twice, so one whose delivery is unclear is lost, and one that is three hours late is dropped. Notes also show while writing and on the home page on the day.
6. **Queue, recurring posts and API:** not built. They come if they are missed.

### Phase 7, in order

1. **YouTube, built** (`internal/youtube`): connecting with a login that Tapal keeps alive, one video with a title, text and cover, who can see it, made for kids, AI and paid labels, first comment. The video is uploaded as private and resumed after a break; at the planned time only its visibility changes, so nothing goes out twice and an unclear answer always gets settled. Since 2 November 2026 Google no longer keeps videos of unverified apps private. **Left, all needing a real channel:** that a video really becomes public, whether subscribers are notified, the cover of a Short, whether YouTube turns down a second upload of the same file as a duplicate while a private copy from an earlier try is still there, and whether Google asks for a home page before the app can be published. Tags, category, playlists and subtitles are not built.
2. **Link previews, polls, people on Instagram and playlists, built:** link cards on Facebook and LinkedIn, polls on Threads and LinkedIn, tags and collaborators on Instagram, and a playlist on YouTube. Tapal does not read web pages itself, so LinkedIn's title and picture come from the user. **Left, needing real accounts:** link cards and polls with a self-service LinkedIn app, how Threads counts the characters of a choice, tags in a carousel of videos, and how soon Instagram shows an invitation.
3. **Results, built** (`internal/schedule/results.go`): asked in the background, an hour after a post and then ever less often for 30 days. Never for X, which charges for it, nor for a LinkedIn profile, which has none. Each post remembers which account sent it, so another login is never used. YouTube's and LinkedIn's rules on keeping numbers are followed: 30 days without asking again, and a year. **Left, needing real accounts:** the names of Facebook's numbers for Reels and Stories, and what Threads does with a login that asks for a permission the app does not have.
4. **Schedules kept by the platforms, decided against** (2026-12-28): Facebook Pages and YouTube let an app hand over a post with its time, and Instagram, Threads, LinkedIn and X do not. Tapal sends everything itself, so it has to be running when a post is due. A server is the way to have that always.
5. **AI apps, built** (`internal/web/mcp.go`): an MCP server at `/mcp`, off at first, with a key of its own that is kept as a hash. Written without a library against the versions 2026-07-28 and 2025-11-25, without sessions. Four tools: status, list, save and add a file. No deleting, no posting at once, no accounts, and nothing sooner than 10 minutes. At most 200 saves and 3 GB of files an hour, and the user can allow drafts only. YouTube videos stay drafts, because the user has to see YouTube's terms. **Left:** apps that accept only OAuth, and trying it in more apps.

### Phase 6, in order

1. **Guides for each platform, checked** on 2026-12-24 against the official pages: an overview, every step, and what to do when connecting fails. **Left:** following them with real accounts.
2. **Downloads, built:** `go run ./release` makes one file each for Windows, macOS and Linux, on Intel or AMD and on ARM, with checksums and the licences of everything inside. The version comes from the Git tag. GitHub tests every push on Windows and Linux, and a release on macOS too. A tag such as `v0.1.0` also makes a draft release, which the owner publishes by hand. **Left:** the first run on GitHub, which is also the first on Windows. The programs are not signed, because that costs money every year, so Windows and macOS warn at the first start.
3. **Easy first start, built:** without settings, Tapal asks for a password and writes `.env` next to the program. Settings that exist already are used as before. The server steps were followed in Debian 13 and Ubuntu 26.04 containers, and in a real Proxmox CT, where Tapal came back after a restart and sent the post that was waiting. **Left:** a real Windows computer, a downloaded copy on a Mac, and someone else who installs it with only the guide.

### Real tests, from 2026-12-26

What has been tried is ticked off in [docs/real-tests.md](docs/real-tests.md).

- One Meta app holds Facebook, Instagram and Threads. The system user token works for Facebook and Instagram. Text posts with a first comment or reply went out on a Facebook Page and on Threads. **An Instagram picture went out** from a server with its own domain, with the files under `/files`.
- **Files, built:** a file is deleted a day after every post with it has gone out. Its row stays, marked `gone`, so the calendar still shows what was there.
- **Docker, works:** `Dockerfile` and `docker-compose.yml`, built and running on Dokploy behind Cloudflare.
- **X by hand, built:** without an X app, a due post waits as `unknown` with a note of its own, and opens `x.com/intent/tweet`, which is free. The user settles it like any unclear post, or puts it into the scheduler of x.com before its time. A small window above x.com (Document Picture-in-Picture, Chrome and Edge) shows the day and time and brings the next post. A thread waits for its time, because the scheduler of X takes single posts only. The window then goes through its parts, and the user pastes them. X's link has no field for a date. Driving the website of X with a browser was turned down: its rules forbid it.
- LinkedIn: a profile is connected. The Page waits for LinkedIn's review.
- **Left:** pictures on the other platforms, videos, a Threads chain, a LinkedIn post, X, and whether others see posts while the Meta app is unpublished.

### Phase 0 checklist

- **Meta:** app owned by the company's business portfolio, Page and Instagram account connected, user is an admin. Make a system user token. Going Live needs an icon, category, contact email, a privacy page on any public address and a data deletion address, which can be the same page; perhaps also a terms address. For Threads, also invite the account as a Threads Tester and accept.
- **LinkedIn:** one app with "Share on LinkedIn" and "Sign in with LinkedIn using OpenID Connect" for the profile. A second, new app with no other product to apply for the Community Management API: registered organisation, business email, privacy policy.
- **X:** Web App type, credits bought, spending limit set in the Console.

Tests that decide what gets built, most important first:

1. **Meta:** post while the app is in Development mode, then Live. Can someone logged out see each post?
2. **X:** post a two-part chain. Since February 2026 cheap access allows replies only when the original author mentioned you, and X does not say whether your own posts are an exception. If it fails, X gets no chains and no first reply.
3. **LinkedIn profile:** add a first comment with only `w_member_social`. LinkedIn's own pages disagree on whether this is allowed.
4. **LinkedIn profile:** text with every reserved character, one image, several images, a video and a PDF through `/rest/posts`.
5. **Meta:** a system user token for a Page post, an Instagram post and a direct Instagram video upload. If it works, no login or redirect setup is needed. Also: a Facebook post created hidden and then made public.
6. **Meta:** can the app go Live without a verified business? Meta's pages disagree.
7. **Threads and Instagram:** a 1 GB video through Funnel.
8. **Meta:** can an app that only posts be given to a system user? One page says only apps with ads access can.
9. **Threads:** a login through a `*.ts.net` address, and how Hindi letters count towards 500.

## 12. Risks

| Risk | Plan |
|---|---|
| Meta hides posts while the app is in Development mode | Meta's docs say people with a role on the app need no review; go Live and test in phase 0 |
| X does not allow replying to your own post through cheap access | Test in phase 0; without it, no chains or first reply on X |
| LinkedIn does not allow a first comment on profiles without a restricted permission | Test in phase 0; otherwise Tapal shows the comment to paste, with a link to the post |
| LinkedIn cuts a post off silently at an unescaped bracket | Escape all 15 reserved characters; test with a real post |
| New Meta apps cannot use the separate Instagram login | Use a system user token, with Facebook Login for Business as the fallback |
| Meta ends logins of apps that are idle for 90 days | Tapal checks every login once a day |
| LinkedIn rejects Page access | Personal profiles still work |
| LinkedIn retires API versions after a year: 202611 ends on 2027-11-16, and then posting stops | Version in one constant; the setup checker warns 60 days before |
| X changes its prices | Keep prices in one place and label them as estimates |
| X logins last 2 hours | Refresh automatically; save the new refresh token before using the new login |
| The machine is off when a post is due | Missed-post rule; recommend an always-on CT |
| The feature list grows until Tapal is as heavy as the others | Speed targets are tested; section 1 lists what stays out |
