# YouTube Data API v3: what Tapal uses (checked 2026-12-28)

Marks: **[C]** confirmed in Google's own docs. **[I]** my inference. **[U]** unconfirmed, needs a real test.

No live API call was made. Everything comes from reading docs.

| Key | URL |
|---|---|
| INSERT | https://developers.google.com/youtube/v3/docs/videos/insert |
| VIDEO | https://developers.google.com/youtube/v3/docs/videos |
| UPDATE | https://developers.google.com/youtube/v3/docs/videos/update |
| RESUME | https://developers.google.com/youtube/v3/guides/using_resumable_upload_protocol |
| THUMB | https://developers.google.com/youtube/v3/docs/thumbnails/set |
| COMMENT | https://developers.google.com/youtube/v3/docs/commentThreads/insert |
| LISTS | https://developers.google.com/youtube/v3/docs/playlists/list |
| ITEMS | https://developers.google.com/youtube/v3/docs/playlistItems, and its pages `/list` and `/insert` |
| STATS | https://developers.google.com/youtube/v3/docs/videos/list |
| ERRORS | https://developers.google.com/youtube/v3/docs/errors |
| QUOTA | https://developers.google.com/youtube/v3/determine_quota_cost |
| AUDIT | https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits |
| LOG | https://developers.google.com/youtube/v3/revision_history (newest entry 2026-12-21) |
| OAUTH | https://developers.google.com/identity/protocols/oauth2 and its page `/web-server` |
| AUDIENCE | https://support.google.com/cloud/answer/15549945 |
| POLICY | https://developers.google.com/youtube/terms/developer-policies |
| BRAND | https://developers.google.com/youtube/terms/branding-guidelines |
| LOCKED | https://support.google.com/youtube/answer/7300965 |
| SHORTS | https://support.google.com/youtube/answer/15424877 |
| COVERS | https://support.google.com/youtube/answer/72431 |
| PRIVACY | https://support.google.com/youtube/answer/157177 |

## Public videos without an audit

- **[C]** Since 2 November 2026, videos from unverified projects "are no longer restricted to private viewing mode" (LOG). AUDIT and VIDEO say the same.
- **[U]** LOCKED, a help page, still lists uploads by an unverified service as a reason for a locked private video. Tapal reads the visibility back after publishing, and says so if YouTube keeps a video private.

## Login

- **[C]** One scope is enough for uploads, visibility, covers, reading and comments: `youtube.force-ssl`. Comments take no other.
- **[C]** `access_type=offline` gives a refresh token, and without `prompt=consent` only the first time.
- **[C]** An External app in "Testing" gets refresh tokens that end after 7 days. In production they last, unless they go unused for 6 months or the user takes them back. Tapal uses its login every day.
- **[C]** "Personal" apps work only for the account that made them, and cannot be changed later (AUDIENCE). They need no publishing and have no 7-day limit (15549945). **[U]** Whether that covers a channel with several managers.
- **[C]** Redirect addresses need https, except on localhost.

## Uploading

- **[C]** `POST /upload/youtube/v3/videos?uploadType=resumable`, then `PUT` to the address in `Location`. After a break, a `PUT` with `Content-Range: bytes */SIZE` answers 308 with what has arrived, or 201 with the video if everything has. 404 means that the address is over.
- **[C]** Title: 100 characters. Description: 5,000 characters (VIDEO, in English and Norwegian; an entry of 2014 in LOG still said bytes). Neither takes `<` or `>`. Files up to 256 GB.
- **[C]** In an update, `embeddable` and `publicStatsViewable` turn off when left out, so Tapal always sends them.
- **[C]** Without `paidProductPlacementDetails`, nothing is declared, so Tapal always sends it.
- **[C]** Covers: JPEG or PNG, up to 50 MB, for channels with a confirmed phone number. For a Short only once YouTube has processed the video.
- **[C]** Upright or square videos of up to 3 minutes are Shorts.
- **[C]** YouTube Help (9230970, 7389684): the first time a video becomes public, subscribers are notified, at most 3 times a day for one channel. **[U]** Whether that holds for videos from the API.
- **[C]** In an update, `selfDeclaredMadeForKids` and `containsSyntheticMedia` stay as they are when left out. Tapal leaves them out, so that a choice made in YouTube Studio is kept.
- **[C]** A cover sent before a Short is processed can get lost, so Tapal waits as long as there is time.

## Playlists

- **[C]** `playlists.list` with `mine=true` gives the channel's own playlists, 50 on a page. `playlistItems.insert` adds a video. The scope above covers both (LISTS, ITEMS).
- **[C]** A private video cannot show up in a public playlist (PRIVACY). **[U]** Whether `insert` takes one: no page says so. So Tapal adds the video once it is visible. That also leaves nothing in a playlist when a post is changed after its upload.
- **[C]** "In general, playlists do allow duplicate videos" (LOG), but ERRORS also has `videoAlreadyInPlaylist` (409). Tapal asks with `playlistItems.list` and `videoId` before every try, and takes a 409 as success. **[U]** How soon a video that was just added shows up there.
- **[C]** Refusals: `playlistNotFound` (404), `playlistContainsMaximumNumberOfVideos` (403), `playlistItemsNotAccessible` (403), `videoNotFound` (404). The video stays out, with a warning.

## Results

- **[C]** `videos.list` with `part=statistics` gives `viewCount`, `likeCount` and `commentCount`, as text. The scope above covers it (STATS). Videos that are gone or cannot be read are left out of the answer.
- **[I]** Numbers that are hidden or turned off are missing from the answer. The page does not say so.
- **[C]** POLICY III.E.4.b: view counts and other statistics of the user's own videos may be kept for more than 30 days, but an app "must still verify every 30 days that its authorization to access the video uploader's data has not been revoked" and "that the video has not been deleted". Statistics got without the owner's permission may be kept for 30 days at most, so Tapal takes none from a channel that is not the connected one.
- **[C]** POLICY III.E.4: numbers from YouTube must not be used to work out new ones, such as a total or a score. When the user asks for it, stored data must be deleted within 7 days, and within 30 days after the permission is taken back.

## Limits

- **[C]** 100 uploads a day for each project, counted apart. Everything else shares 10,000 units a day: update 50, cover 50, comment 50, adding to a playlist 50, looking 1. Both start again at midnight Pacific Time.
- **[C]** Channels have a daily upload limit of their own (`uploadLimitExceeded`).

## Rules that shape Tapal (POLICY, BRAND)

- Users choose the title and who can see the video, and nothing is added to their text.
- YouTube's terms and Google's privacy policy are linked where the user connects.
- The page where a video is sent off shows the notice from section 9.1 of the API terms, word for word.
- Disconnecting ends the login at Google too. If Google does not confirm, the user is told to remove the app there.
- App keys never go into an open source project: every user makes their own.
