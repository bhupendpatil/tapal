# Threads API: what publishing supports (checked 2026-12-22)

Marks: **[C]** confirmed in Meta's own docs or Meta's own sample app. **[3P]** third-party source only. **[I]** my inference. **[U]** unconfirmed, needs a real test.

No live API call was made. Everything comes from reading docs.

Source keys (official pages; add `.md` for raw markdown; index: https://developers.facebook.com/documentation/threads/llms.txt)

| Key | URL |
|---|---|
| POSTS | https://developers.facebook.com/documentation/threads/posts |
| REF | https://developers.facebook.com/documentation/threads/reference/publishing |
| OVER | https://developers.facebook.com/documentation/threads/overview |
| TROUBLE | https://developers.facebook.com/documentation/threads/troubleshooting |
| ALT | https://developers.facebook.com/documentation/threads/posts/accessibility |
| START | https://developers.facebook.com/documentation/threads/get-started |
| APP | https://developers.facebook.com/documentation/threads/get-started/create-an-app |
| AUTH | https://developers.facebook.com/documentation/threads/get-started/get-access-tokens-and-permissions |
| LONG | https://developers.facebook.com/documentation/threads/get-started/long-lived-tokens |
| DEBUG | https://developers.facebook.com/documentation/threads/troubleshooting/debug-access-token |
| REPLY | https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/create-replies |
| REPLIES | https://developers.facebook.com/documentation/threads/retrieve-and-manage-replies/retrieve-replies |
| RMGMT | https://developers.facebook.com/documentation/threads/reply-management |
| GET | https://developers.facebook.com/documentation/threads/retrieve-and-discover-posts/retrieve-posts |
| PROFILE | https://developers.facebook.com/documentation/threads/threads-profiles |
| TEXTATT | https://developers.facebook.com/documentation/threads/create-posts/text-attachments |
| POLL | https://developers.facebook.com/documentation/threads/create-posts/polls |
| SPOIL | https://developers.facebook.com/documentation/threads/create-posts/spoilers |
| GHOST | https://developers.facebook.com/documentation/threads/create-posts/ghost-posts |
| QUOTE | https://developers.facebook.com/documentation/threads/posts/quote-posts |
| GEO | https://developers.facebook.com/documentation/threads/posts/geo-gating |
| LOC | https://developers.facebook.com/documentation/threads/create-posts/location-tagging |
| IGSTORY | https://developers.facebook.com/documentation/threads/create-posts/share-to-ig-stories |
| DELETE | https://developers.facebook.com/documentation/threads/posts/delete-posts |
| LOG | https://developers.facebook.com/documentation/threads/changelog (newest entry 2026-08-18) |
| SAMPLE | https://github.com/fbsamples/threads_api (Meta's sample app: README and src/index.js) |
| MODES | https://developers.facebook.com/documentation/development/build-and-test/app-modes |
| REVIEW | https://developers.facebook.com/documentation/resp-plat-initiatives/individual-processes/app-review |
| PERMS | https://developers.facebook.com/documentation/development/permissions |
| GERR | https://developers.facebook.com/docs/graph-api/guides/error-handling |
| IGERR | https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes |

## Read again 2026-12-28

- [C] More than 5 links stop a reply too, not only a post.
- [C] A poll is `poll_attachment`, a JSON string in the form field, in text-only posts. The options have 1 to 25 "characters"; how those are counted is not said. Nothing is said against a topic, `reply_control`, `is_made_with_ai` or replies together with a poll. POLL, REF
- [U] Meta's sample app counts the 25 in UTF-8 bytes. Tapal counts characters, so Threads may refuse a long choice with emoji or in Hindi. That happens before anything is posted.
- [C] Results: `GET /{media-id}/insights?metric=views,likes,replies,reposts,quotes,shares`, with `threads_manage_insights`. Each is `data[].values[0].value`. `views` and `shares` are "in development". Reposts, quotes and shares are three separate metrics; Tapal adds them up. https://developers.facebook.com/documentation/threads/insights
- [C] `replies` of a first post counts all replies, of a reply only the direct ones. The numbers leave out those of nested replies. So for a chain Tapal asks for `root_post` of the last part, and shows the results of the first. [I] The user's own later parts and first reply are in `replies` too.
- [C] `threads_manage_insights` is optional in the app's use case, and has to be added there. APP
- [3P] Threads refuses the whole login when it is asked for a permission that the app does not have. Meta's pages do not say. So Tapal asks for this one only with `THREADS_RESULTS=yes`, and a login without it is fine.
- [C] Publishing a container again returns the post it has become. If that is refused, the post is out all the same.
- [C] The newest entry in the changelog is of 18 August 2026. Sections 7 and 9 are from before Tapal was built.

## Read again 2026-12-24

- [C] **"Starting March 22, 2027, only public 18+ profiles will be able to use the Threads API."** OVER. Not in the changelog. What happens to a private profile that is already connected is not said.
- [C] The use case can be added to an app that has **Manage everything on your Page**, and never removed. https://developers.facebook.com/documentation/development/create-an-app
- [C] Fields in the use case's Settings: Client OAuth Settings, Deauthorize callback URL, Data Deletion Requests URL, then **Save**. Not said to be mandatory there, but publishing needs a data deletion URL. APP
- [C] `threads_basic` is there by default, the others are added. APP
- [C] Limits, scopes, token life and the 90-day rule are unchanged. POSTS, OVER, LONG

---

## 1. Host, login, tokens, access

**Host**
- [C] `https://graph.threads.com/v1.0/...`; `graph.threads.net` also works. OVER, LOG (2025-06-06)
- [C] Token endpoints have no version: `/oauth/access_token`, `/access_token`, `/refresh_access_token`. AUTH, LONG
- [C] Token goes in `access_token` or in an `Authorization: Bearer` header. START. Use the header: it keeps tokens out of URLs and logs. [I]
- [C] The app has two ID/secret pairs. Use the **Threads** app ID and secret, not the Meta app ones. START

**Login steps** [C] AUTH, LONG
1. Browser: `https://threads.com/oauth/authorize?client_id&redirect_uri&scope&response_type=code&state`. Scope is comma-separated, or URL-encoded space-separated.
2. Callback: `?code=...#_`. Strip `#_` if copied from the address bar. The code works once, for 1 hour. Cancel gives `error=access_denied&error_reason=user_denied&error_description=...`.
3. `POST https://graph.threads.com/oauth/access_token` with `client_id, client_secret, code, grant_type=authorization_code, redirect_uri` (identical to step 1). Returns `access_token`, `token_type`, `user_id`; valid 1 hour.
4. `GET https://graph.threads.com/access_token?grant_type=th_exchange_token&client_secret&access_token`. Returns `access_token, token_type, expires_in` (about 60 days).
5. `GET /v1.0/me?fields=id,username,name,threads_profile_picture_url,is_verified`. PROFILE. Store **this** `id`.

Go warning: [C] `user_id` in step 3 is a JSON number too big for float64. Decode to `int64` or `json.Number`, never `any`. AUTH. [3P] One developer found the step 3 ID was refused for publishing (code 100, subcode 33) and the `/me` ID worked: https://deepakness.com/raw/threads-api-publishing-fix/ (2026-09-10). A float-rounded ID would give the same symptom. [I]

**Scopes** [C] START, REPLY, IGSTORY, LOC, DELETE

| Scope | Needed for |
|---|---|
| `threads_basic` | Everything |
| `threads_content_publish` | Publishing, quota check |
| `threads_manage_replies` | **Chains** (any `reply_to_id`), and the reply quota |
| `threads_read_replies` | GET on reply endpoints (see section 6: checking chain parts) |
| `threads_delete` | Deleting |
| `threads_location_tagging` | Locations |
| `threads_share_to_instagram` | Share to Instagram Story |

- [C] New scopes need a new login; ask for the full list each time. AUTH. So ask for the first four from the start.

**Refresh** [C] LONG, START
- `GET /refresh_access_token?grant_type=th_refresh_token&access_token`. Token must be at least 24 hours old and not expired. New life: 60 days. No secret needed.
- An expired token cannot be refreshed: the user must log in again.
- The **permission grant** is separate and lasts 90 days. Refresh renews it only for **public** profiles. **Private profiles must log in again every 90 days.**
- `GET /v1.0/debug_token?input_token=...&access_token=TH|<APP_ID>|<APP_SECRET>` gives `is_valid`, `expires_at`, `data_access_expires_at`, `scopes`. App token accepted since 2026-08-18. DEBUG, LOG
- [I] Refresh weekly. Show the earlier of `expires_at` and `data_access_expires_at`. Whether the second field equals the 90-day grant is [U].

**Redirect URI**
- [C] Must exactly match a registered URI; the dashboard may add a trailing slash. AUTH
- [C] Meta's sample README: "Threads apps do not accept `localhost` in redirect URLs" and "OAuth redirects require HTTPS". SAMPLE. The main docs do not state this rule.
- Seen on 2026-12-26: an address that is not in the list gives `URL blocked`, `error_code` 1349168, on a page of threads.com, so Tapal hears nothing. The documentation does not mention it. A made-up address, `https://tapal.example/connect/threads`, is accepted.
- [C] The sample uses `https://threads-sample.meta:8000/callback`, an invented name mapped to 127.0.0.1 in the hosts file, with an mkcert certificate. So the address need not be public, and a port is allowed. SAMPLE
- [3P] Conflict: Postiz docs list `http://localhost:4200/...` for local use: https://docs.postiz.com/providers/threads. Trust Meta's sample.
- [I] A private Tailscale Serve `https://<machine>.<tailnet>.ts.net/...` address should work, since only the browser visits it. [U] until tried.
- [I] Fallback without any HTTPS: register an HTTPS URI that need not load, and let the user paste the final address into Tapal, which reads `code` and `state`.
- [3P] The dashboard also requires Deauthorize and Data Deletion callback URLs before it saves; Postiz docs say to reuse the redirect address. APP lists both fields but does not say they are mandatory.

**Skipping the login** (read again 2026-12-24: Meta's Threads pages name no way to get a token without the login page. Tapal uses the login, with a pasted address where there is no https.)
- [C] Docs mention generating tokens for testers in the Graph API Explorer. LOC. [3P] Postiz: choose `threads.net`, "Generate Threads Access Token". [U] whether that token is short- or long-lived. If short-lived, step 4 above converts it. A "paste a token" field would be the simplest first version. [I]

**Testers versus App Review**
- [C] Without advanced access you can post only for **Threads testers** of the app. POSTS
- [C] Add at App roles > Roles > Add People > Threads Tester. The user accepts under Threads Account settings > Website permissions. START
- [C] App Review is not required if only people with a role use the app. REVIEW. So Tapal users never need review for the main permissions.
- [C] **Visibility risk.** MODES (general Meta page): data made in Development mode, "such as test posts, can only be seen by role users", and becomes visible once the app is Live. [U] whether this applies to Threads posts; no Threads page says. Test in phase 0 from a logged-out browser.
- [C] Going Live ("Publish") needs an app icon (512 to 1024 px, under 5 MB), a **privacy policy URL**, and a **data deletion URL or instructions**; also a data protection contact for EU business. APP
- [3P] Postiz says to complete "Finish customization" and that the API may not work before that.
- [C] Location search with standard access always searches "Menlo Park". Real search needs App Review. LOC
- [C] Permission terms describe a "business app" and prohibit "consumer app" use. PERMS. Matters only if review is requested. [I]

---

## 2. Post types

**General flow** [C] POSTS, REF

| Type | Calls in order |
|---|---|
| Text | `POST /{uid}/threads` (`media_type=TEXT`, `text`), then `POST /{uid}/threads_publish` (`creation_id`) |
| Image | Same, `media_type=IMAGE`, `image_url`, optional `text`, `alt_text` |
| Video | Same, `media_type=VIDEO`, `video_url`, optional `text`, `alt_text` |
| Carousel | One container per item (`is_carousel_item=true`, `media_type`, URL, `alt_text`); then parent `media_type=CAROUSEL`, `children=id1,id2`, `text`; then publish the parent |
| Chain part | Any of these plus `reply_to_id=<published media ID of previous part>` |

- Poll `GET /{container}?fields=status,error_message` until `FINISHED` between create and publish. Meta says to wait about 30 seconds.
- [I] Poll every child before creating the parent, then poll the parent. Docs do not say children must be FINISHED first.
- [I] Text containers should be ready at once; poll once instead of a fixed 30 second sleep.
- Permalink: `GET /{media-id}?fields=permalink,shortcode,timestamp`. `permalink` is **omitted** if copyright-flagged, so treat it as optional. GET
- `is_carousel_item` is "Required" in POSTS but "Optional, default false" in REF.

**Limits** [C] POSTS, OVER

| Item | Limit |
|---|---|
| Text | 500 characters |
| Links | 5 unique URLs; more fails at container creation with `THREADS_API__LINK_LIMIT_EXCEEDED` |
| Carousel | 2 to 20 items, images and videos mixed; counts as one post |
| Image format | JPEG or PNG. WebP, HEIC, GIF are not listed, so convert |
| Image size | 8 MB; ratio up to 10:1; under 320 px wide scaled up; over 4096 x 4096 scaled down; converted to sRGB |
| Video container | MOV or MP4, moov atom first, **no edit lists** |
| Video codec | H.264 or HEVC, progressive, closed GOP, 4:2:0, 23 to 60 fps |
| Video size | Width up to 1920 px; ratio 0.01:1 to 10:1 (9:16 recommended); 100 Mbps; 1 GB; over 0 and up to 300 seconds |
| Audio | AAC, up to 48 kHz, mono or stereo, 128 kbps |

There is no cover or thumbnail parameter in REF. [C]

**Character counting**
- [C] "Emojis are counted as the number of UTF-8 bytes." POSTS
- [I] Count non-emoji graphemes as 1 and emoji graphemes as their UTF-8 byte length. A simple emoji costs 4; a four-person family costs 25.
- [U] Whether accented or non-Latin letters (Hindi, for example) count as 1 or as bytes. A search summary of Buffer's help page says all text is counted in bytes, which conflicts with Meta's wording; the page itself could not be opened (HTTP 429). Test a 200-letter Hindi post. If it fails, count bytes for everything.
- [U] Whether URLs count at full length. No discount is documented: count full length. Same for the 500 limit on image, video and carousel text: assume it applies.
- [C] Link counting: unique URLs in `text`, plus `link_attachment` (or `text_attachment.link_attachment_url`) if different. POSTS, TEXTATT

**Reply chains** [C] REPLY
- Needs `threads_manage_replies` as well as basic and publish. The user must own the root post, which is always true for Tapal.
- Part N uses the **media ID from publishing part N-1**, never a container ID. Parts can have media.
- Replies count against a separate 1,000 per 24 h quota. OVER. [U] whether a chain part also uses the 250 quota.

**Long text attachment** [C] TEXTATT
- `text_attachment` JSON: `plaintext` (required, up to 10,000 characters), `link_attachment_url`, `text_with_styling_info` [`{offset, length, styling_info:[bold|italic|highlight|underline|strikethrough]}`], ranges must not overlap.
- Text-only posts and replies. Not with a poll. Not with a second link attachment if the post already has one.

---

## 3. Alt text

- [C] Parameter: **`alt_text`** on `POST /{uid}/threads`. ALT, REF
- [C] Limit: **1,000 characters**. REF
- [C] **Images and videos**, both. Not text-only posts. ALT
- [C] Works on "image, video, and carousel posts". ALT
- [C] **Carousel: set it on each child container.** Shown in Meta's sample (`addAttachmentFields` puts `alt_text` on every child and none on the parent). SAMPLE. The written docs do not spell out child or parent.
- [C] Read it back: `GET /{media-id}?fields=alt_text`. ALT
- [C] Set at container creation. No edit endpoint appears in REF, so it cannot be fixed after publishing.
- [U] Whether emoji in alt text count as bytes; what happens over 1,000. Block at 1,000 in Tapal.
- [I] Leave the parameter out when empty. Remind the user when an image has none.

---

## 4. Direct upload or public URL

- [C] **Always a public URL.** `image_url` and `video_url` are the only media inputs in REF. Meta downloads the file. START: media "must be hosted on a publicly accessible server at the time of the attempt."
- [C] No byte upload, resumable upload or `upload_type` is documented for Threads. REF, LOG
- [I] Text posts, polls, GIFs, links and text attachments need no public URL. **Threads text can ship without Funnel.**
- [I] Serve files from the **first container call** until every container is `FINISHED`, not only at the publish step. Meta may fetch more than once.
- [3P] Meta's fetcher is `facebookexternalhit` / `Facebot`; robots.txt rules or bot blocking cause failures: https://www.ayrshare.com/docs/help-center/technical-support/meta-media-crawler-blocked.md. Media port: allow everything in `/robots.txt`.
- [I] Send correct `Content-Type` and `Content-Length`; support HEAD and Range (`http.ServeContent` does this).
- Funnel (Tailscale docs, https://tailscale.com/kb/1223/funnel): only `*.ts.net` names, ports 443, 8443, 10000, TLS only, and "non-configurable bandwidth limits". [U] whether a 1 GB video arrives before Meta's timeout, which is not documented. Test a large file.
- [3P] Image downloads sometimes fail for no reason (code 1, subcode 2207052) and work on retry. deepakness.com, as above.

---

## 5. Other options (all on container creation)

| Option | Parameter | Restrictions | Mark, source |
|---|---|---|---|
| Topic | `topic_tag` | 1 to 50 characters; no `.` or `&`; one per post; any type. Without it, the first valid `#tag` in the text becomes the topic. `#1` does not | [C] POSTS |
| Link card | `link_attachment` | Text-only. Default: first URL in the text. A Threads post link quotes that post | [C] POSTS |
| Poll | `poll_attachment` = `{"option_a","option_b","option_c","option_d"}` | Text-only; 2 to 4 options; 1 to 25 characters (sample checks 25 UTF-8 **bytes**). No duration parameter documented. Not with a text attachment | [C] POLL, SAMPLE |
| GIF | `gif_attachment` = `{"gif_id","provider":"GIPHY"}` | Text-only. Tenor ended 2026-03-31. Picking a GIF needs GIPHY's own API; a user's own `.gif` file cannot be posted as a GIF | [C] POSTS, LOG |
| Media spoiler | `is_spoiler_media=true` | Image, video, carousel. On the carousel parent it covers all items | [C] SPOIL |
| Text spoiler | `text_entities` = `[{"entity_type":"SPOILER","offset","length"}]` | Up to 10. Offset unit (bytes, UTF-16, code points) is [U] | [C] SPOIL |
| Quote | `quote_post_id` | All types; wins over a post link in `link_attachment`; fails if the post is missing or not quotable. Needs a media ID, not a URL; on text posts a permalink works in `link_attachment` | [C] QUOTE |
| Who can reply | `reply_control` | `everyone`, `accounts_you_follow`, `mentioned_only`, `parent_post_author_only`, `followers_only` | [C] REF |
| Reply approval | `enable_reply_approvals` | Not on ghost posts | [C] RMGMT |
| Location | `location_id` | Needs `threads_location_tagging`; search useless without App Review; 500 searches per 24 h | [C] LOC, OVER |
| Countries | `allowlisted_country_codes` | ISO alpha-2, comma-separated. Only if `GET /me?fields=is_eligible_for_geo_gating` is true. Errors: `THREADS_API__FEATURE_NOT_AVAILABLE`, `THREADS_API__GEO_GATING_INVALID_COUNTRY_CODES` | [C] GEO |
| Ghost post | `is_ghost_post=true` | Text-only, archived after 24 h, cannot be a reply, only text spoilers allowed with it | [C] GHOST |
| Instagram Story | `crossreshare_to_ig=true`, `crossreshare_to_ig_dark_mode` | All types. Needs `threads_share_to_instagram` and a linked account (otherwise creation fails). Publish may return `crossreshare_to_ig_status` = `SUCCESS` or `FAILED`; the Threads post stays up if it fails; missing means unknown. This makes a **Story**, not a feed post | [C] IGSTORY |
| AI label | `is_made_with_ai=true` | All types; on the carousel **parent only**, a child gives an error | [C] REF |
| One-step text | `auto_publish_text=true` | Text only. Returned ID is the published post. **Do not use**: a timeout leaves no container ID to check | [C] REF; advice [I] |

- Repost `POST /{media-id}/repost` and delete `DELETE /{media-id}` (100 per 24 h, scope `threads_delete`) exist. [C] REF, DELETE
- No native scheduling parameter and no edit endpoint are in REF. [C] by absence.
- `share_to_feed`, collaborators, user tags: not in REF. Mentions are plain `@name` in the text. [I]

---

## 6. Limits, status, errors, timeouts

**Quota** [C] OVER, TROUBLE
- 250 posts, 1,000 replies, 100 deletes, 500 location searches per rolling 24 h.
- `GET /{uid}/threads_publishing_limit?fields=quota_usage,config,reply_quota_usage,reply_config` returns `data[0].quota_usage` and `config{quota_total,quota_duration}`. Read the totals from the response.
- The post limit is enforced at `threads_publish`.
- API calls: 4,800 x impressions per 24 h, minimum 10 impressions, so at least 48,000. Not a concern for one user.

**Container status** [C] TROUBLE

| `status` | Meaning | Tapal |
|---|---|---|
| `IN_PROGRESS` | Still processing | Keep polling |
| `FINISHED` | Ready to publish | Publish |
| `PUBLISHED` | Already out | `published` |
| `ERROR` | See `error_message` | `failed`; fix media |
| `EXPIRED` | Not published within 24 h | Not posted; new container is safe |

- `error_message`: `FAILED_DOWNLOADING_VIDEO`, `FAILED_PROCESSING_AUDIO`, `FAILED_PROCESSING_VIDEO`, `INVALID_ASPEC_RATIO` (Meta's spelling), `INVALID_BIT_RATE`, `INVALID_DURATION`, `INVALID_FRAME_RATE`, `INVALID_AUDIO_CHANNELS`, `INVALID_AUDIO_CHANNEL_LAYOUT`, `UNKNOWN`.
- Meta advises one check per minute for up to 5 minutes. [I] For small images, check after a few seconds, then slow down. Long videos may need more than 5 minutes; as nothing is posted yet, waiting is safe.

**After a timeout on publish: the key finding** [C] TROUBLE

> "If the status is `PUBLISHED`, the post has already been published. Sending the `POST /{threads-user-id}/threads_publish` request again with the same `creation_id` doesn't publish it again. Instead, it returns the ID of the existing post."

Recovery, given the container ID was saved **before** publishing:
1. `GET /{container}?fields=status,error_message`.
2. `PUBLISHED`: call `threads_publish` again with the same `creation_id` to get the media ID. Mark `published`.
3. `IN_PROGRESS`: wait and check again.
4. `EXPIRED` or `ERROR`: not posted. `failed`, safe to retry with a new container.
5. `FINISHED`: not published yet. Wait about a minute and check again; if still `FINISHED`, publish the **same** `creation_id`. [I] The promise covers `PUBLISHED`; a race with a request still in flight is not documented. Never make a new container here.
6. Cannot tell, or the status call fails: `unknown`. Cross-check by listing `GET /me/threads?fields=id,text,permalink,timestamp&since=...` or, for chain parts, `GET /me/replies?fields=id,text,timestamp,replied_to,permalink` (GET, REPLIES), matching time, text and `replied_to`.

- A timeout on **container creation** never posts anything (without `auto_publish_text`), so making a new container is safe. [C] by design.
- [U] How long a published container ID can still be queried. Check soon after restart.
- [I] `/me/replies` probably needs `threads_read_replies`.

**Error codes**
Threads has **no published error table**. [C] by absence. Only the `THREADS_API__...` names above and the container messages are documented. The table uses the general Graph guide (GERR, [C] for Graph, [U] for Threads) and the Instagram table (IGERR, by analogy).

| Class | Codes | Action |
|---|---|---|
| Reconnect | 190 (subcodes 458, 460, 463, 467), 102; 10 and 200 to 299 = missing permission | Stop, ask to reconnect. No retry |
| Retry later | 4, 17, 341 rate limits; 1, 2 temporary; 368 temporary block (wait long) | Back off; three tries. If returned by **publish**, check the container first, as 1 and 2 may be ambiguous |
| Definitely not posted | Any 4xx error from container creation; 100 bad parameter; 506 duplicate; `THREADS_API__LINK_LIMIT_EXCEEDED` | `failed`; user fixes |
| Media fetch failed | 2207052 (seen on Threads as code 1, [3P]), 2207003 | Safe automatic retry of the container |
| Not ready | IG 9007 / 2207027 | Poll, then publish again |
| Daily limit | IG 9 / 2207042 | Wait; read the quota endpoint |
| Ambiguous | Timeout, dropped connection, 5xx or unreadable body on `threads_publish` | Recovery steps above |

- Error body: `error.message, type, code, error_subcode, error_user_title, error_user_msg, fbtrace_id`. GERR. Save `fbtrace_id`.
- OAuth endpoint errors have a **different shape**: `{error_type, code, error_message}`. [C] AUTH
- [I] Decide on `code` and `error_subcode`, never on message text. Unknown codes on creation = failed; on publish = check the container.

---

## 7. PLAN.md: corrections and gaps

**Wrong or out of date**
1. **Section 5, unknown posts.** "It becomes `unknown`" is too pessimistic for Threads. With a saved container ID Tapal can find the answer itself. Keep `unknown` for when the check fails. Needs a new `container_id` (and creation time) per target **and per chain part** in section 7 data, written before publishing.
2. **Section 6, media window; section 9 "served only while a post using them is publishing".** Must include the preparation stage: container creation until `FINISHED`.
3. **Section 2 "500 characters".** Emoji count as UTF-8 bytes; the current counter must do the same. Long posts up to 10,000 characters exist as a text attachment.
4. **Section 2 "Threads: images 8 MB; video 1 GB and 5 minutes".** Correct but incomplete: see limits in section 2 here (20 items, 5 links, 23 to 60 fps, 1920 px, no edit lists, moov first).
5. **Section 9 "No domain is needed".** True for running it. But a Live Meta app needs a privacy policy URL and a data deletion URL, and media needs a public hostname (Funnel gives one). Tapal could host a generic privacy page in its own public docs.
6. **Section 12, Development mode.** Meta's docs say review is not needed for role users (REVIEW), and that Development-mode data is hidden from non-role users (MODES). So: go Live without review, then test. Not proven for Threads.
7. **Section 1 speed target / section 5.** Meta suggests about 30 seconds between create and publish. Prepare containers some minutes before the due time (they last 24 h) and publish on time. If the user edits the post, drop the containers.

**Missing**
- Alt text in the composer for images **and videos**, per carousel item, limit 1,000, with a reminder. The `media` table already has the column.
- Scopes, especially `threads_manage_replies` for chains.
- Threads Tester invitation and acceptance, in setup guide and checker.
- Login expiry: 60 days with automatic refresh; 90-day re-login for private profiles.
- Redirect rule: HTTPS and not `localhost`. Offer Tailscale Serve, with paste-the-address as fallback.
- Quota check, link count check, video file checks (edit lists, moov position, codec, fps).
- `robots.txt` on the media port.
- Text-only Threads posting works with no public media link; the setup checker should say so.

**Suggested options, by value for one person** [I]
- First: alt text, `topic_tag`, `reply_control`, chains, link card, AI label.
- Next: poll, spoiler media, quote by link, text attachment, Instagram Story share.
- Skip: GIF search (extra GIPHY key), locations (needs review), countries (needs eligibility), ghost posts, reply approvals (no inbox in Tapal), reposts, `auto_publish_text`.

---

## 8. Go client outline

```
create(params) -> container ID        save it before going on
wait(container) -> FINISHED | ERROR   poll
publish(container) -> media ID        on timeout: recover(container)
permalink(media ID)                   optional; failure here is not a failed post
```

- Send form-encoded POST bodies; JSON-valued parameters (`poll_attachment`, `text_attachment`, `gif_attachment`, `text_entities`) are JSON strings inside form fields. [C] per examples.
- Keep IDs as strings everywhere except the OAuth `user_id`.
- Base URL as a field, so tests use a fake server.

## 9. Phase 0 tests to settle the [U] items

1. Post with the app in Development mode; open it logged out. Go Live; look again.
2. Register a `*.ts.net` redirect and log in.
3. Alt text on both carousel items; read `children{alt_text}` back.
4. 200 Hindi letters, and one long URL near 500: does it pass?
5. Publish, then publish the same `creation_id` again: same ID? Query the container next day.
6. 1 GB video through Funnel.
7. Read the quota after a chain: which counters moved?
8. Is an Explorer-made token short- or long-lived?
