# YouTube Data API v3: what Tapal uses (checked 2026-12-27)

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

## Public videos without an audit

- **[C]** Since 2 November 2026, videos from unverified projects "are no longer restricted to private viewing mode" (LOG). AUDIT and VIDEO say the same.
- **[U]** LOCKED, a help page, still lists uploads by an unverified service as a reason for a locked private video. Tapal reads the visibility back after publishing, and says so if YouTube keeps a video private.

## Login

- **[C]** One scope is enough for uploads, visibility, covers, reading and comments: `youtube.force-ssl`. Comments take no other.
- **[C]** `access_type=offline` gives a refresh token, and without `prompt=consent` only the first time.
- **[C]** An External app in "Testing" gets refresh tokens that end after 7 days. In production they last, unless they go unused for 6 months or the user takes them back. Tapal uses its login every day.
- **[C]** "Personal" apps work only for the account that made them, and cannot be changed later (AUDIENCE). **[U]** Whether that covers a channel with several managers.
- **[C]** Redirect addresses need https, except on localhost.

## Uploading

- **[C]** `POST /upload/youtube/v3/videos?uploadType=resumable`, then `PUT` to the address in `Location`. After a break, a `PUT` with `Content-Range: bytes */SIZE` answers 308 with what has arrived, or 201 with the video if everything has. 404 means that the address is over.
- **[C]** Title: 100 characters. Description: 5,000 characters (VIDEO, in English and Norwegian; an entry of 2014 in LOG still said bytes). Neither takes `<` or `>`. Files up to 256 GB.
- **[C]** In an update, `embeddable` and `publicStatsViewable` turn off when left out, so Tapal sends the whole status.
- **[C]** Without `paidProductPlacementDetails`, nothing is declared, so Tapal always sends it.
- **[C]** Covers: JPEG or PNG, up to 50 MB, for channels with a confirmed phone number. For a Short only once YouTube has processed the video.
- **[C]** Upright or square videos of up to 3 minutes are Shorts.
- **[U]** Whether subscribers are notified when a private video becomes public. No page says.

## Limits

- **[C]** 100 uploads a day for each project, counted apart. Everything else shares 10,000 units a day: update 50, cover 50, comment 50, looking 1. Both start again at midnight Pacific Time.
- **[C]** Channels have a daily upload limit of their own (`uploadLimitExceeded`).

## Rules that shape Tapal (POLICY, BRAND)

- Users choose the title and who can see the video, and nothing is added to their text.
- YouTube's terms and Google's privacy policy are linked where the user connects.
- Disconnecting ends the login at Google too.
- App keys never go into an open source project: every user makes their own.
