# Tapal plan

Last updated: 2026-12-22. Phase 1 is in progress.

## 1. What it is

A small, fast, self-hosted social post scheduler for one person. One binary, one data folder, one `.env` file.

- Written in Go. Runs on Windows, macOS and Linux (x86 and ARM). Main target: a Proxmox CT.
- Licence: AGPL-3.0.
- **Not included:** AI, inbox, teams, analytics, image or video editors, a hosted service.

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
| Facebook | Pages | Text, images, video, Reels, Stories | No personal profiles |
| Instagram | Business and Creator accounts | Images, carousels, Reels, Stories | Images must be JPEG at a public URL |
| Threads | Own profile | Text, images, video, carousels, chains | Media at a public URL; 500 characters |
| LinkedIn personal | Own profile | Text, images, video, PDF | Reconnect every 60 days |
| LinkedIn Page | Company Page | Same as personal | Needs LinkedIn's approval |
| X | Own account | Text, images, GIF, video, chains | $0.015 per post, $0.20 with a link |
| YouTube | Own channel | Video | Uploads stay private until Google audits the app |

Documented limits that Tapal checks before scheduling include:

- LinkedIn PDF: 100 MB and 300 pages
- Facebook Reels: 3 to 90 seconds
- Threads: images 8 MB; video 1 GB and 5 minutes
- X: images 5 MB; video 512 MB and 20 minutes without Premium

Each platform's full limits are confirmed against its docs when that platform is built.

## 3. Features

**Writing**
- One post to many accounts, with optional different text for each
- Live preview, character count and media checks before scheduling
- Autosave
- Paste or drag in images, videos and PDFs
- Saved hashtag groups and signatures
- Duplicate a post with one click
- Chains on X and Threads; first comment where the platform's API allows it
- Warning when the same text was recently posted or is already scheduled

**Scheduling**
- Exact time, the next free slot in a queue, or now, with a few seconds to undo
- Recurring posts
- Calendar with drag to reschedule, plus a list view

**Reliability**
- No double posts after a crash
- Missed-post rule after downtime
- Alerts for failed posts and expiring logins, sent to a webhook address

**Running it**
- Setup checker for keys, redirect URLs, media link and logins
- `tapal backup` and `tapal restore`
- X cost per post and a monthly cap
- Mock mode
- Small REST API for creating and listing posts

## 4. Screens and UI

The design is the user-approved **Day Strip**, in `static/`: cream and postbox red, rounded shapes, one colour per platform, large pictures, few words.

1. **Login**
2. **Home:** a write box, the Day Strip (the next 14 days, with dots for posts and **+** for free days), then the coming posts as cards. The strip stays visible while scrolling, so a card can be dragged onto a day. Problems sit behind one small "to fix" button. Month view is one tap away.
3. **Composer:** full screen. Round account buttons, one preview at a time, and a mark on any account with a problem.
4. **Accounts:** guided setup that checks each platform as it is connected, login expiry, and the exact redirect URL to copy
5. **Settings:** queue slots, saved hashtags and signatures, time zone, X cap, alerts

UI rules:

- Every error says what happened and how to fix it: "LinkedIn login expired. Reconnect", not "Error 401".
- Everything works on a phone, with a keyboard and with a screen reader. Dragging always has a non-drag alternative.
- Light and dark mode follow the system setting.
- Keyboard shortcuts for new post, save and schedule.
- Can be installed on a phone like an app, through the private HTTPS address.
- No loading screens: the page arrives with its posts already inside it.

## 5. How publishing works

Each post has one **target** per account, so Facebook can succeed while X fails.

| Status | Meaning |
|---|---|
| `scheduled` | Waiting for its time |
| `publishing` | Saved before the first request is sent |
| `published` | Done, with a link to the live post |
| `failed` | Definitely not posted; safe to retry |
| `unknown` | May have been posted; the user checks |
| `missed` | More than 1 hour late; the user decides |

- If Tapal restarts and finds a target in `publishing`, it becomes `unknown`. It is never resent blindly.
- Automatic retries happen only when the platform clearly did not accept the post, such as a rate limit. Three tries at most.
- Chains record each published part, so a retry continues from the next part.
- Uploading and processing media happens before the final publish step and is safe to repeat.
- X posts that would exceed the monthly cap are stopped and reported.
- **Post now** waits a few seconds on the server before publishing, so undo works even if the browser is closed.
- Times are stored in UTC. Queues and recurring posts use the time zone in Settings, so daylight saving changes do not move them.

## 6. Media

- Files are stored on disk and streamed, never loaded whole into memory.
- Images are converted to JPEG and resized when a platform needs it.
- Video is checked but not converted. Unsupported files are refused with the reason.
- **Sent directly:** Facebook, LinkedIn, X.
- **Through a public link:** Instagram images and Threads media. Instagram video can be uploaded directly with Meta's business login; otherwise it uses the link too.

## 7. Data

SQLite in the data folder, with media beside it.

| Table | Holds |
|---|---|
| `accounts` | platform, name, platform ID, encrypted tokens, expiry |
| `posts` | text and chain parts, scheduled time, repeat rule, draft flag |
| `targets` | post, account, own text, status, error, published part IDs, link, X cost |
| `media` | post, random file name, type, size, alt text, order |
| `slots` | account, weekday, time |
| `snippets` | saved hashtag groups and signatures |
| `settings` | time zone, X cap, alert address |
| `sessions` | hashed login session, expiry |

`tapal backup` works while Tapal is running and creates one zip of the database and media. It leaves out `.env`, which must be saved separately: without `TAPAL_SECRET_KEY` the tokens cannot be read and accounts must be reconnected.

## 8. Configuration (`.env`)

```
TAPAL_PASSWORD=
TAPAL_SECRET_KEY=            # encrypts tokens
TAPAL_API_TOKEN=             # empty = API off
TAPAL_ADDR=127.0.0.1:8080    # dashboard
TAPAL_MEDIA_ADDR=127.0.0.1:8081
TAPAL_BASE_URL=              # HTTPS address of the dashboard, used for logins
TAPAL_MEDIA_URL=             # public HTTPS address of the media port
TAPAL_DATA_DIR=./data
TAPAL_MOCK=true              # pretend to publish

META_SYSTEM_USER_TOKEN=      # optional, if the phase 0 test works
FACEBOOK_APP_ID=
FACEBOOK_APP_SECRET=
INSTAGRAM_APP_ID=
INSTAGRAM_APP_SECRET=
THREADS_APP_ID=
THREADS_APP_SECRET=
LINKEDIN_CLIENT_ID=          # personal profile
LINKEDIN_CLIENT_SECRET=
LINKEDIN_PAGE_CLIENT_ID=     # company Page, probably a separate app
LINKEDIN_PAGE_CLIENT_SECRET=
X_CLIENT_ID=
X_CLIENT_SECRET=
```

Each user creates their own developer apps. A platform with empty keys is shown as "not set up".

## 9. Network and security

- Everything runs locally. **No domain is needed.**
- **Two ports.** Tailscale Funnel makes only the media port public, for Instagram and Threads. The dashboard uses a separate port.
- Media files have random names and are served only while a post using them is publishing.
- Platform logins need an HTTPS address for the dashboard, reachable only from the user's own browser. Tailscale Serve provides it privately.
- Tapal refuses to start without a password and key. Login attempts are rate limited.
- Forms are protected against cross-site requests, and platform logins check `state`.
- Tokens are encrypted with AES-GCM and never logged. Anyone with root on the CT can still read them.

## 10. Code

Go standard library plus `modernc.org/sqlite`. One HTML page with plain CSS and JS, embedded in the binary. Another dependency needs a strong reason.

```
main.go         start-up, config, commands
backup.go       backup, restore, cleaning up unused media
store.go        SQLite
scheduler.go    due posts, status changes, queue, repeats
web.go          pages, login, API, media port
media.go        checks and image conversion
crypto.go       token encryption
platform.go     the interface every platform implements, plus mock
facebook.go  instagram.go  threads.go  linkedin.go  x.go
static/  deploy/tapal.service
```

Tests cover status changes, stopping at each publishing step, restart recovery, time zones, backup and restore, encryption, login, the speed targets, and each platform against a fake API server.

## 11. Phases

| Phase | Work | Done when |
|---|---|---|
| 0. Access (user) | Create the developer apps; publish one test post on each platform by hand | Each post is visible to people with no role on the app |
| 1. Core and UI | Home and composer first, then login, scheduler, autosave, media upload, previews, undo, duplicate, mock mode, backup and restore, `systemd` unit | The user has tried and approved the screens; mock posts publish on time in a CT and survive a restart; speed targets pass |
| 2. Facebook and LinkedIn | All their media types, setup checker, alerts. LinkedIn Page once approved | Real scheduled posts appear on both |
| 3. Instagram and Threads | Funnel guide, carousels, Reels, Stories, chains, token refresh | Every media type is posted for real |
| 4. X | Media, chains, cost and monthly cap | Real posts appear, and the cost shown matches the bill |
| 5. Workflow | Queue, recurring posts, first comment, saved hashtags and signatures, duplicate warning, phone install, API | Each works in mock mode and on one real platform |
| 6. First release | Builds for every OS, setup guides, README | Someone else installs it using only the guide |
| 7. More | YouTube, then others | Per platform |

Phase 1 does not wait for phase 0. Phase 2 does.

### Phase 0 checklist

- **Meta:** app owned by the company's business portfolio, Page and Instagram account connected, user is an admin, app is Live. Set up Threads as well.
- **Meta test:** try a system user token for Facebook and Instagram. If it works, the Facebook login and redirect setup can be skipped.
- **LinkedIn:** one app for the personal profile, verified by the company Page. Apply now for Page posting, probably with a second app.
- **X:** read and write permission, billing, and a spending limit if X offers one.

## 12. Risks

| Risk | Plan |
|---|---|
| Meta hides posts while the app is in Development mode; sources conflict on whether going Live needs review | Test in phase 0; submit for review if needed |
| Postiz users report that new Meta apps force a "Unified login" that breaks Instagram connections | Support the new login, or use the system user token |
| LinkedIn rejects Page access | Personal profiles still work |
| LinkedIn retires old API versions (202601 ends on 2027-01-15) | Keep the version in one constant; start on the newest |
| X changes its prices | Keep prices in one place and label them as estimates |
| X logins last 2 hours | Refresh automatically; save the new refresh token before using the new login |
| The machine is off when a post is due | Missed-post rule; recommend an always-on CT |
| The feature list grows until Tapal is as heavy as the others | Speed targets are tested; section 1 lists what stays out |
