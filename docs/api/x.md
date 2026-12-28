# X API v2 for publishing: state on 2026-12-22

Read again on 2026-12-24: login, prices, reply rule and chunked upload are unchanged, and nothing in the changelog up to 2026-12-21 touches posting. The pages say nothing about a port on `http://127.0.0.1`, about what comes back when someone cancels, or about replying to your own post.

Read for the guide's setup steps on 2026-12-24:
- [C] The button is **Create App** in APPS and **New App** in https://docs.x.com/x-api/getting-started/getting-access. The form asks for a name, a description and a use case. Credentials are shown once.
- [C] Purchased credits do not expire. https://docs.x.com/developer-terms/ppu-agreement Free credits: $20 after a card and a first purchase, up to $50 more for auto-recharge, ending after 3 months. https://docs.x.com/x-api/getting-started/free-credits
- [C] A callback that does not match gives code 415, "Callback URL not approved for this client application." APPS
- [C] `client-forbidden`: "App not enrolled or lacks required access". ERR
- [C] Media limits: MEDIA and MBEST still say 512 MB, LOG 2026-09-01 still says 8 GB. Unresolved.

Marks: **[C]** confirmed in X's own docs or OpenAPI spec. **[3P]** third-party only. **[I]** my inference. **[U]** not confirmed.
Nothing was tested against the live API. Spec used: https://docs.x.com/openapi.json, version 2.175.
Refused or blocked at source: devcommunity.x.com (403), help.x.com (403), the old developer.x.com alt-text page (402). Facts resting on them are marked.

Source keys
- SPEC https://docs.x.com/openapi.json (create-post page: https://docs.x.com/x-api/posts/create-post)
- PRICE https://docs.x.com/x-api/getting-started/pricing
- BILL https://docs.x.com/x-api/fundamentals/post-cap
- LOG https://docs.x.com/changelog
- MEDIA https://docs.x.com/x-api/media/introduction
- MBEST https://docs.x.com/x-api/media/quickstart/best-practices
- CHUNK https://docs.x.com/x-api/media/quickstart/media-upload-chunked
- META https://docs.x.com/x-api/media/create-media-metadata
- DICT https://docs.x.com/x-api/fundamentals/data-dictionary
- ERR https://docs.x.com/x-api/fundamentals/response-codes-and-errors
- RATE https://docs.x.com/x-api/fundamentals/rate-limits
- MANAGE https://docs.x.com/x-api/posts/manage-tweets/introduction
- INTEG https://docs.x.com/x-api/posts/manage-tweets/integrate
- CHARS https://docs.x.com/fundamentals/counting-characters
- OAUTH https://docs.x.com/fundamentals/authentication/oauth-2-0/authorization-code
- OFLOW https://docs.x.com/fundamentals/authentication/oauth-2-0/user-access-token
- EXCH https://docs.x.com/fundamentals/authentication/oauth-2-0/oauth-1-0a-token-exchange
- APPS https://docs.x.com/fundamentals/developer-apps
- GUIDE https://docs.x.com/developer-guidelines

## Read again 2026-12-28

FORUM is devcommunity.x.com, posts by X staff.

- [FORUM 278237] Replies in your own threads succeed. The reference still leaves this out.
- [FORUM 257909, 257250] Apps may @mention only people who are already part of the conversation.
- [C] The limit of one cashtag holds for self-serve API customers only, not for posting by hand.
- [U] `GET /2/users/{id}/tweets`: the fields page says `tweet.fields`, the OpenAPI file only `post.fields`. Tapal sends the first. If X refuses it, the post stays on "Check this".
- [C] OAuth 1.0a ends on 2027-03-31. Tapal uses OAuth 2.0.

## 1. Login

- **OAuth 2.0 with PKCE is the only choice.** OAuth 1.0a is disabled for new apps and retires for old ones on 2027-03-31. [C] APPS, EXCH
- Scopes to request: `tweet.read tweet.write users.read media offline.access`. [C]
  - Create post: `tweet.read tweet.write users.read`; all media calls: `media`. SPEC
  - `media.write` is a deprecated alias of `media`. OAUTH
  - Without `offline.access` there is no refresh token. OAUTH
- Authorize: `https://x.com/i/oauth2/authorize` with `response_type=code, client_id, redirect_uri, scope, state (max 500 chars), code_challenge, code_challenge_method=S256`. [C] OAUTH
- Token: `POST https://api.x.com/2/oauth2/token`, form encoded. [C] OFLOW
  - First: `grant_type=authorization_code, code, redirect_uri, code_verifier`.
  - Refresh: `grant_type=refresh_token, refresh_token`.
  - Confidential client: HTTP Basic `client_id:client_secret`. Public client: `client_id` in the body, no Basic.
- The authorization code expires after **30 seconds**. [C] OAUTH
- Access token: 2 hours. Refresh token: **about 6 months, single use**; each refresh returns a new one and kills the old one. Save it before using the new access token, and allow one refresh at a time per account. [C] EXCH
  - Whether 6 months restarts at each refresh is [U].
  - If the refresh response is lost, the user probably has to log in again. [I] Refresh well ahead of a due post, not at the moment of posting.
- Revoke: `POST https://api.x.com/2/oauth2/revoke` with `token`. [C] OFLOW
- App type: "Web App" or "Automated App / Bot" is confidential and gets a secret; "Native App" and "Single Page App" are public. [C] APPS. Use **Web App** [I]: the plan already has `X_CLIENT_SECRET`. Leaving the secret empty could select the public flow.
- Callback URLs: exact match including trailing slash, at most 10 per app. For local use register `http://127.0.0.1...`, **not `localhost`**. `https://` in production. [C] APPS
  - `http://127.0.0.1:8080/...` with an explicit port follows from exact match but no doc shows a port. [I]
  - A CT needs an SSH tunnel to 127.0.0.1 or Tailscale Serve HTTPS. Plain http to a LAN IP: [U], avoid.
- Identify the account: `GET /2/users/me?user.fields=subscription_type,verified_type`, 75/15 min. `subscription_type`: Basic, Premium, PremiumPlus or None. [C] SPEC, RATE
- Setup: create the app at https://console.x.com, set callback and type, buy credits. A verified phone number is needed to buy credits. [C] APPS, https://docs.x.com/developer-terms/ppu-agreement
- `client-forbidden` with `reason: client-not-enrolled` is a setup problem, not a login problem. [C] SPEC

## 2. Posts and threads

`POST https://api.x.com/2/tweets`, JSON, `Authorization: Bearer <user token>`. Success is **201** `{"data":{"id","text"}}`. Unknown body fields are rejected (`additionalProperties:false`). IDs are strings. [C] SPEC

- `text`: required unless media is given. [C]
- Reply: `"reply":{"in_reply_to_tweet_id":"..."}`. A thread is one call per part, each replying to the previous returned id. There is no single "create thread" call. [C]/[I]
- **Reply rule (since 2026-02-23, self-serve):** replies are only allowed when the original author mentioned or quoted the replying account. [C] LOG, INTEG
  - The written rule has **no stated exception for replying to yourself**. OpenTweet says "Self-replies were never in scope" (https://opentweet.io/how-to/fix-x-api-reply-restriction), and scheduler vendors still advertise threads (https://docs.zernio.com/platforms/twitter). **[3P]. Test a 2-part thread before building chains.**
  - "Additional restrictions" exist for mentioning and quoting other users; details sit on the blocked forum. [C] that they exist, [U] what they are.
- **At most 1 cashtag (`$ABC`) per post** for self-serve. More are rejected. [C] INTEG
- Delete: `DELETE /2/tweets/{id}`, returns `data.deleted`, $0.010. [C]
- Edit: same POST with `edit_options.previous_post_id`; needs Premium, makes a new id. Window: 30 minutes, 5 edits per https://docs.x.com/x-api/fundamentals/edit-posts, but "within the last hour" per LOG 2025-10-03. **Docs conflict.** Out of scope for v1.
- Newer calls: `POST /2/posts/drafts` saves a draft in the user's X account; Articles have `/2/articles/draft` and `/2/articles/{id}/publish`. No endpoint that schedules a normal post was found in the spec. [C] SPEC

### Character counting [C]
Config: https://raw.githubusercontent.com/twitter/twitter-text/master/config/v3.json ; CHARS

- Limit 280 weighted. Normalise to NFC first.
- Weight 1: U+0000-10FF (0-4351), U+2000-200D (8192-8205), U+2010-201F (8208-8223), U+2032-2037 (8242-8247). Everything else, CJK included: 2.
- A whole emoji sequence (ZWJ, skin tone, flag) counts 2.
- Every URL counts 23, whatever its length. twitter-text also detects bare domains such as `example.com`.
- Attached media counts 0.
- Go: the standard library has no NFC. `golang.org/x/text/unicode/norm` is the plain answer; without it, decomposed accents over-count (safe direction). [I]
- Long posts: up to 25,000 characters with Premium. [C] LOG 2024-08-20, SPEC ("at most 280 unless the account has X Premium"). Which tiers qualify, and how 25,000 is counted: [U]. Use `subscription_type` as the hint. No special field is needed.

## 3. Media

All on `https://api.x.com`, scope `media`. [C] SPEC, CHUNK

| Step | Call | Body |
|---|---|---|
| Small image | `POST /2/media/upload` | multipart `media`, `media_category=tweet_image` |
| Start | `POST /2/media/upload/initialize` | JSON `media_type`, `total_bytes`, `media_category` |
| Chunk | `POST /2/media/upload/{id}/append` | multipart `segment_index` (0-9999), `media`; 8 MB max, 4 MB if JSON/base64 |
| Finish | `POST /2/media/upload/{id}/finalize` | none |
| Poll | `GET /2/media/upload?command=STATUS&media_id=ID` | |

- The old `command=INIT/APPEND/FINALIZE` form must not be used. [C] CHUNK
- Finalize without `processing_info`: ready. Otherwise wait `check_after_secs` and poll until `succeeded` or `failed` (`pending`, `in_progress` between). [C]
- Use `data.id` as the media id. **It lives 24 hours**: the example shows `expires_after_secs: 86400`; read the real field each time. [C as example value]. Upload near the due time, and upload again after an expiry.
- Categories for posts: `tweet_image`, `tweet_gif`, `tweet_video`. A DM category makes the post fail later. [C] MBEST
- **Per post: up to 20 photos, or 1 GIF, or 1 video.** [C] MEDIA, SPEC (`maxItems` 20). Third parties and X's help pages still say 4. Mixing is not offered in the docs. Whether 20 works for every account: [U]; test 5+.

| Type | Limits | Mark |
|---|---|---|
| Image | JPG, PNG, WEBP (GIF); 5 MB | [C] MBEST |
| GIF | 15 MB chunked, 5 MB simple; 1280x1080; 350 frames; 300 million total pixels | [C] MBEST |
| Video, no Premium | 0.5 s to 20 min; 512 MB | [C] MEDIA |
| Video, Premium | 6 hours; 16 GB | [C] MEDIA |
| Video format | MP4/MOV, H.264, AAC-LC mono/stereo, max 60 fps, 1:3 to 3:1, 32x32 to 1280x1024, 4:2:0, progressive, no open GOP | [C] MBEST; container from SPEC enum, which also lists webm and mp2t |

- Conflict: LOG 2026-09-01 says 8 GB without Premium and 125 min with. The three live docs pages agree on 512 MB and 6 h. Use the lower live values.
- Limits are checked **again at post time**: 403 `This user is not allowed to post a video longer than N minutes.` [C]
- Video captions: `POST /2/media/subtitles` (`id`, `media_category:"TweetVideo"`, `subtitles{id,language_code,display_name}`), SRT, 1 MB. [C] SPEC, MEDIA

## 4. Alt text

- `POST https://api.x.com/2/media/metadata`, scope `media`. [C] META
```json
{"id":"MEDIA_ID","metadata":{"alt_text":{"text":"A red kite over the sea"}}}
```
- Returns 200 with `data.id` and `data.associated_metadata`. Limit **1,000 characters** (`maxLength`). [C] SPEC. How it counts emoji: [U].
- One call per media item.
- **Images: yes.** DICT: "Alt text can only be added to images at the moment." [C]
- **GIF: unclear.** X's help pages, seen only in a search summary, say still images and GIFs. Page refused fetching. [U]
- **Video: no** by both sources; use an SRT caption file.
- The endpoint does not document an error for the wrong type.
- Order: upload, (poll), alt text, then create the post. It needs a media id, so it must follow upload. That it must precede the post is [I]; no doc describes adding it afterwards.
- **Billed: "Media Metadata" $0.005 per request.** [C] PRICE. Rate: 500/15 min per user. [C] RATE
- If the call fails, stop before posting: nothing is public, and repeating is safe. [I]
- Check afterwards: `expansions=attachments.media_keys&media.fields=alt_text`. [C] DICT

## 5. Other options on the create body

| Option | Field | Restrictions | Mark |
|---|---|---|---|
| Poll | `poll.options` (2-4, 1-25 chars), `poll.duration_minutes` (5-10080) | Not editable. Poll with media: treat as exclusive [I] | [C] SPEC |
| Quote | `quote_tweet_id` | **Enterprise only. Not on pay-per-use.** Leave out | [C] create-post page |
| Who can reply | `reply_settings`: `following`, `mentionedUsers`, `subscribers`, `verified` | Omit for everyone. `poll.reply_settings` is ignored | [C] SPEC |
| Community | `community_id`, `share_with_followers` | Field still in the spec, but X announced Communities would close in May 2026 (https://techcrunch.com/2026/04/23/x-is-shutting-down-communities-because-of-low-usage-and-lots-of-spam/). Leave out | [C] field, [3P] closure |
| Super followers | `for_super_followers_only` | Eligibility rules not documented | [C] field |
| AI label | `made_with_ai: true` | "contains AI-generated media" | [C] SPEC |
| Paid label | `paid_partnership: true` | Shown as paid promotion | [C] MANAGE |
| Tag people | `media.tagged_user_ids` (max 10) | Needs user ids; silently dropped if they disallow it | [C] SPEC, INTEG |
| Location | `geo.place_id` | Silently dropped if location is off in the profile. No v2 place search found | [C] INTEG |
| Sensitive media | `metadata.sensitive_media_warning` on `/2/media/metadata` | Object has **no documented inner fields**; no field on the post itself | [U], do not build |
| Clip | `clip{post_id,start_seconds,end_seconds}` | Another post's video, 5-60 s | [C] SPEC |

Worth building: `reply_settings`, `made_with_ai`, `paid_partnership`, polls.

Policy [C] GUIDE: scheduled content is allowed. No unsolicited mentions, and no identical content across several X accounts. The Automated label applies to bot accounts.

## 6. Prices [C] PRICE

Prepaid credits, no subscription and no minimum. X says prices can change and the Console is authoritative.

| Call | Price |
|---|---|
| Create post, each thread part | $0.015 |
| Create post containing a URL | $0.200 |
| Summoned reply | $0.010 |
| Alt text (Media Metadata) | $0.005 per media item |
| Delete post | $0.010 |
| Own posts, `GET /2/users/{id}/tweets` | $0.001 per post returned, only if the logged-in user **owns the developer app**; otherwise $0.005 |
| One post, `GET /2/tweets/{id}` | $0.005 |
| User lookup | $0.010 per user; `/2/users/me` is not on the reduced-price list |
| Media upload, append, finalize, status | **Not on the price list.** X staff in the developer forum: one charge for each file, at finalize, not for appends or status (/t/274646, 2026-08-31); still being checked on 2026-10-27 (/t/279445). Tapal counts $0.015 for each |
| `/2/usage/*` | Not on the price list, [U] |

- Worked examples: text $0.015; 4 photos with alt text $0.095; 5-part thread $0.075; same thread with a link in one part $0.260.
- What counts as a URL is **not defined** (x.com links, bare domains). Estimate $0.20 for anything twitter-text sees as a URL. [I]
- "Only successful responses that return data are billed." [C] BILL
- Repeat reads of the same item in one UTC day are normally charged once (soft guarantee). [C]
- Spending limit per billing cycle: set in the Console; requests are blocked when reached. Auto-recharge is optional, at most one per 5 minutes. [C]
- Balance: `GET /2/usage/credits` returns `total_balance`, `prepaid_balance`, `free_balance` in USD. [C] SPEC. The spec lists no scope, though `developer.billing.read` exists and one 403 reason is `billing-scope-missing`; scope needed: [U].
- `GET /2/usage/tweets` counts **post reads, not spending**, and needs the app-only Bearer token. Not useful for a cost cap. [C]
- So the monthly cap must be a local ledger. Its month is not X's billing cycle. [I]
- New accounts can get $20 free after the first purchase; expires after 3 months. [C] https://docs.x.com/x-api/getting-started/free-credits

## 7. Limits, errors, and unclear results

### Rate limits [C] RATE
| Call | Per user | Per app |
|---|---|---|
| `POST /2/tweets` | 100/15 min | 10,000/24 h |
| `DELETE /2/tweets/{id}` | 50/15 min | |
| `POST /2/media/upload` | 500/15 min | 50,000/24 h |
| initialize, append, finalize | 1,875/15 min | 180,000/24 h |
| status | 1,000/15 min | 100,000/24 h |
| metadata | 500/15 min | 50,000/24 h |
| own posts | 900/15 min | 10,000/15 min |

INTEG gives other post numbers (200/15 min, plus 300 per 3 hours). Use the lower. The X account's own daily posting limits also apply; figures [U].
Headers: `x-rate-limit-limit/-remaining/-reset`, `x-user-limit-24hour-*`, `x-app-limit-24hour-*`, `retry-after` (seconds, on 429), `x-request-id` (log it).

### Error handling
Body: `type`, `title`, `detail`, `status`. Match on HTTP status and the last part of `type`. [C] ERR. The grouping below is [I].

| Result of `POST /2/tweets` | Meaning for Tapal |
|---|---|
| 201 | Published; save `data.id` at once |
| 400 `invalid-request` | Failed. Fix the content |
| 401 | Refresh once, retry once; then reconnect |
| Token endpoint 400 `invalid_grant` | Reconnect |
| 402 `credits-depleted` | Failed. Add credits (`billing_url`) |
| `spend-cap-reached` (status not documented) | Failed. X's spending limit reached; do not retry |
| 403 `missing-scopes` | Reconnect (`missing_scopes` lists them) |
| 403 `client-forbidden` | Setup problem: app or billing not enrolled |
| 403 `not-authorized-for-resource` | IP allowlist [C], or by [3P] reports the reply rule |
| 403 `user-suspended` type | Account problem; stop |
| 403 with "duplicate content" in `detail` | See below |
| Other 403 (`about:blank`) | Failed; show `detail` |
| 429 `usage-capped` | Failed; do not retry |
| Other 429 | Not posted; wait `retry-after`. `limit_window` is `1s`, `15m` or `24h` |
| 500, 502, 503, 504 | **Unknown.** ERR says "wait and retry", but that is unsafe for a post |
| Timeout or dropped connection after sending | **Unknown** |
| Could not connect at all | Not posted; safe to retry |

Notes: `type` may be `about:blank` on 429 (LOG 2026-12-01), so test the status first. A 2xx may carry `errors`; trust `data.id`.

**Duplicate:** wording "You are not allowed to create a Tweet with duplicate content", HTTP 403. [3P] https://opentweet.io/answers/x-api-403-forbidden-posting . Not in the current docs. Near-identical text may also trigger it; window unknown. After an unclear first try it suggests the post **is** live: check before marking it failed.

### Idempotency-Key (new, and the best protection)
`POST /2/tweets` accepts header `Idempotency-Key` (1-255 printable ASCII, no spaces). The same request within 24 hours replays the stored response with `idempotency-replayed: true`, without posting again. [C] SPEC

**But:** "best-effort", and only "when enabled for the calling app... otherwise the header is ignored". How to enable it, and whether pay-per-use apps have it: **[U]**. Related types: `idempotency-key-mismatch`, `idempotency-conflict`, `idempotency-response-unavailable`; meanings not described.

Rule: always send a stored random key per part. **Never rely on it for a resend**, because an ignored header looks the same as a working one until a replay is seen.

### Checking after an unclear result
1. Before sending, store start time, key, exact text, parent id and newest known post id.
2. Wait about 30 s, then `GET /2/users/{id}/tweets?max_results=5&start_time=...&tweet.fields=created_at,referenced_tweets,entities`. `max_results` minimum is 5. For threads do not add `exclude=replies`. [C] parameters. **Naming conflict:** the docs pages use `tweet.fields` (with `referenced_tweets`); SPEC 2.175 names the parameter `post.fields`, with `note_post` and `conversation_id` but no `referenced_tweets`. Confirm which set the live API accepts.
3. Compare after replacing `t.co` links with `entities.urls[].expanded_url`, dropping the trailing media link and decoding HTML entities. For parts, match the parent id. [I]
4. One match: mark `published`. No match: check again after a few minutes, then leave `unknown`. No doc says how fast the timeline updates, so an empty list is **not proof**. [I]

Cost: $0.001 per post returned, so at most $0.005 per check (up to $0.025 if the user does not own the app). An empty answer should cost nothing (BILL).

## 8. PLAN.md: corrections and gaps

Wrong or out of date
1. Section 9, "Platform logins need an HTTPS address": **not for X.** `http://127.0.0.1` is allowed when the browser reaches Tapal there.
2. Section 11, "X: read and write permission": that is an OAuth 1.0a setting. New apps use scopes. Say: Web App type, callback URL, credits, spending limit.
3. "a spending limit if X offers one": it does, in the Console.
4. Section 2 cost: right, but omits **$0.005 per alt text**, and the price is per thread part.
5. Section 12, "X logins last 2 hours": right, but add 6-month single-use refresh tokens and one refresh at a time.
6. Section 5, "a restart makes it unknown; the user checks": Tapal can check by itself for up to $0.005.
7. Section 2 limits (5 MB; 512 MB; 20 min) are correct today.

Missing
1. Risk: the self-serve reply rule could block chains. Test in phase 0.
2. Up to 20 photos, GIF limits, one cashtag, no quote posts.
3. Character counting rules, and Premium detection for 25,000 characters.
4. Media ids expire after 24 hours. "Uploading is safe to repeat" is true, but do not upload at scheduling time.
5. Alt text exists in the `media` table but not in section 3 or as a publishing step.
6. `Idempotency-Key`, `x-request-id`, `retry-after`.
7. Data: per target store the idempotency key, first-send time and last request id; per account store X user id, `subscription_type` and scopes.
8. Post options: who can reply, AI label, paid label, polls.
9. First comment on X is just a self-reply: same reply-rule risk, another $0.015 or $0.20.

## 9. Live tests to run first (roughly $0.10, plus $0.20 if the bare domain counts as a link)
1. Two-part thread on your own account.
2. Same `Idempotency-Key` sent twice; look for `idempotency-replayed`. Use a throwaway post.
3. Alt text on a GIF, read back with `media.fields=alt_text`.
4. Five images in one post.
5. Console charge for a media upload, `/2/users/me`, and a post with a bare domain (this one may cost $0.20 extra).
6. Callback `http://127.0.0.1:8080/...`.
