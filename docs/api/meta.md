# Facebook Pages and Instagram publishing: what the APIs allow

Researched 2026-12-22. Written for the Go client.

**Marks.** `C` = confirmed on developers.facebook.com, read today. `C!` = Meta's own pages contradict each other. `S` = secondary source only. `I` = my inference from Meta's docs. `U` = unconfirmed, needs a real-account test. Nothing here was tested against the live API.

Every fact ends with its source key; the URLs are in section 10. For the `/documentation/` pages, adding `.md` to the URL gives clean Markdown, which is what I read.

## Read again 2026-12-28

- [C] A video that Facebook refuses can keep `video_status: processing` and carry `processing_phase.error.message`. `upload_failed` and `expired` are states too.
- [C] From v27.0, `POST /{page-post-id}` takes `is_ai_generated`. Tapal does this after a normal post. [U] Whether it works for normal videos and photo Stories, so it is not offered there.
- [U] `GET /{page}/videos`: one page lists it, another says it cannot be read. Tapal tries it, then looks in `/feed`.
- [C] Meta advises system user tokens that end after 60 days. Refreshing them needs the app secret, which Tapal does not ask for.
- [C] v21, v22 and v23 end in 2027. v27.0 has no end date yet.

### Links, people and results, read 2026-12-28

- [C] A Facebook post whose `link` cannot be seen by Facebook or the viewer fails. [PAGE-FEED] 1609005 means that Facebook could not read the link. [ERR] `S` A report shows it as code 1500 with subcode 1609005. Tapal treats both as not posted. [U] A `message` that already contains the link: not mentioned. Tapal sends both as they are.
- [C] Instagram `collaborators`: up to 3 names, for pictures, Reels and the carousel container, not Stories. The direct upload of a Reel takes them. [IG-MEDIA] [IG-RES] The format is shown both as a list and with commas; Tapal sends a JSON list.
- [C] `GET /{media}/collaborators` shows only accounts that allow it. [IG-COL] Tapal looks after posting and warns about missing names. [U] Whether an invitation shows up at once.
- [C] `user_tags`: public accounts. `x` and `y` are required on pictures, optional on Stories, and not for videos. The direct upload takes it for Reels, but not for Stories or carousel videos, so those go through the public address. [IG-MEDIA] [IG-RES] [U] Tags on a video in a carousel: allowed by the general description only. Tapal does it only if there is no picture.
- [C] `config_issue: USER_TAGGING_FAILURE`: the post is out without its tags. [IG-MP]
- Errors about names are not in Meta's table. `S` 210 / 2207066 "User not visible" (also for accounts with an age limit), and 110 "Invalid user id". https://developers.facebook.com/community/threads/958810042379350
- [C] Results on Facebook need `read_insights`, `pages_read_engagement` and the ANALYZE task, for videos also `pages_manage_engagement`. Only Pages with 100 likes or more have them. [INS] [VID-INS]
- [C] `post_impressions` and its relatives are gone; `post_media_view` replaces them. [INS-OLD] Reactions, comments and shares come from the post itself. `post_media_view` counts a play or display.
- [C] `GET /{video}/video_insights` without `metric` gives everything. Reels: `fb_reels_total_plays` (with replays), `post_video_likes_by_reaction_type`, `post_video_social_actions`. Other videos: `total_video_views` (3 seconds), `total_video_reactions_by_type_total`, `total_video_stories_by_action_type`. [VID-INS] The names of the types inside are `I`.
- [U] Facebook Stories: `STORY_MEDIA_VIEW` is named in the changes of v25.0, but the page about Stories insights is a 404. Without an answer, Tapal shows no results.
- [C] Results on Instagram need `instagram_manage_insights`. Posts and Reels: `views`, `likes`, `comments`, `shares`, `reposts`, `saved`. Stories: `views`, `shares`, `reposts`, for 24 hours only, and error 10 with fewer than 5 viewers. `replies` is always 0 in Europe and Japan, so Tapal leaves it out. Up to 48 hours late. What is unknown is left out of the answer. [IG-INS]
- [I] 100 / 33 means deleted or not allowed. Tapal stops asking.

## Read again 2026-12-24, for the setup steps in the guide

All `C` unless marked.

- Creating an app: name and contact email, use case **Manage everything on your Page**, business portfolio (verified or not), requirements, **Go to dashboard**. https://developers.facebook.com/documentation/development/create-an-app
- Compatible use cases can be added later and never removed. The page names Threads as compatible with the Pages use case. It does not mention Instagram. Same page.
- Default permissions of the Pages use case: `business_management`, `pages_show_list`, `public_profile`. The rest with **Add**. [PAGE-APP] The first page also calls `pages_manage_engagement` a default. `C!`
- Registering as a developer needs a phone number and an email address. https://developers.facebook.com/documentation/development/register
- `instagram_basic`, `instagram_content_publish` and `instagram_manage_comments` come with the use case **Manage messaging & content on Instagram**. [UNI-START] Whether it fits next to the Pages use case: `U`.
- `ads_management` and `ads_read`: [IG-PUB] says both are also needed when the Page role came through Business Manager, [IG-MEDIA] says one of them. `C!` A system user is that case. Tapal does not check for them.
- System users: at standard access one regular and one admin per business. https://developers.facebook.com/docs/business-management-apis/system-users/overview The app must be in the same portfolio, and "Only apps with Ads Management API standard access and above can be installed". [SYS] Effect on a posting app: `U`.
- Screen names (**System Users**, **Add**, **Assign assets**, **Manage app**, **Generate token**) come from the WhatsApp guide, which uses the same screen. https://developers.facebook.com/documentation/business-messaging/whatsapp/access-tokens
- Publishing: [PAGE-APP] asks for an icon, a privacy policy URL, and a data deletion URL with instructions or a callback. The basic settings page also marks contact email, category, app purpose and **terms of service URL** as required for Live mode, and does not mark the privacy policy. `C!` The button is **Publish** in one page and **Go live** in [REL]. https://developers.facebook.com/documentation/development/create-an-app/app-dashboard/basic-settings
- Privacy policy: "active, publicly available, easily accessible (including by our crawlers), and non-geoblocked URL", saying what data, how, why, and how to request deletion. No host is prescribed. https://developers.facebook.com/terms section 4
- The data deletion URL "may be the relevant section in the application's Privacy Policy". Basic settings page.
- Verification: basic settings says it is not required to go Live, [IG-APP] says it is. `C!` No page says how long it takes.
- Terms 7.e.iii: Meta may end access to a permission not used for 28 days.
- A private Instagram account becomes public when it turns professional. https://www.facebook.com/help/instagram/502981923235522

## 0. Decisions this forces

1. **Pin `v27.0`.** Released 2026-11-04. `C` [CHG]
2. **Do not build "Instagram API with Instagram Login".** "Newly created apps can't set up the Instagram API with Instagram Login." Existing integrations continue, with no end date. `C` [IG-MIG] So `INSTAGRAM_APP_ID` and `INSTAGRAM_APP_SECRET`, `graph.instagram.com` and `instagram_business_*` are useless to a new Tapal user.
3. **One host for both platforms:** `graph.facebook.com`, plus `rupload.facebook.com` for video bytes.
4. **Try a pasted system user token first.** It needs no login page or redirect address, does not expire unless you choose that, and its supported scopes cover Pages and Instagram. `C` [SYS] Whether it works end to end for an app without Advanced Access is `U`. Fall back to Facebook Login for Business with a **User access token** configuration.
5. **The app must leave Development mode**, or only people with a role on it can see the posts. `C` [MODES]
6. **Alt text works on photos only**, on both platforms, and only when creating.

## 1. Versions, hosts, login

### Version

| Version | Released | Ends | |
|---|---|---|---|
| v27.0 | 2026-11-04 | not announced | `C` [CHG] |
| v26.0 | 2026-07-29 | not announced | `C` [CHG] |
| v25.0 | 2026-02-18 | 2028-07-29 | `C` [CHG] |
| v21.0 | 2024-10-02 | 2027-01-21 | `C` [CHG] |

Meta describes the deprecation schedule as 2 years. `C` [V27] Older copies of the version table still show v26.0 as newest; the current one shows v27.0.

Changes that matter:
- v27.0: `is_ai_generated` can be set when **editing** a Page post. `C` [V27]
- All versions since 2026-10-27: `date_format` returns an error, `GET /?ids=` returns an error, `debug` and `pretty` are ignored. `C` [V26]

### Hosts

| Host | Use | |
|---|---|---|
| `graph.facebook.com` | Everything except video bytes | `C` [IG-PUB] [VID-OV] |
| `rupload.facebook.com` | Video bytes: Facebook Reels and Stories, Instagram video | `C` [REELS] [IG-RES] |
| `graph-video.facebook.com` | Deprecated according to the overview, though the publishing guide's example still uses it. Do not use it | `C!` [VID-OV] [VID-PUB] |
| `graph.instagram.com` | Instagram Login only; not for new apps | `C` [IG-MIG] |

### Login options

| Option | Covers | Token | Catch |
|---|---|---|---|
| **A. System user token**, made in Business settings > System users | Pages and Instagram | Never expires, or 60 days with refresh `C` [SYS] | System user and app must be in the same business portfolio; assets are assigned to the system user by hand `C` [TOK] [SYS] |
| **B. Facebook Login for Business, User access token** | Pages and Instagram | User token about 60 days; Page tokens made from it have no expiry date `C` [LONG] | Needs an HTTPS redirect address |
| **C. Facebook Login for Business, system-user token** ("SUAT") | Pages and Instagram | Defaults to never expire `C` [FLB] | Meant for tech providers. Docs say the app's portfolio must be **separate** from the client's, which a one-person setup may not have `C` [FLB]; effect `U` |
| **D. Instagram API with Unified Login** | Instagram only | Same as C `C` [UNI-AUTH] | App must be owned by a business portfolio `C` [UNI-START]. `instagram_manage_messages` is always requested `C` [IG-MIG]. A configuration that offers Instagram login may request only an Instagram account, with or without an ad account, so **it cannot also cover a Page** `C` [IG-MIG] |

Unified Login is a branded form of option C. It does not need a Facebook Page. `C` [UNI] Meta says new Instagram features ship only there. `C` [UNI]

**Docs conflict:** the system user page says "Only apps with Ads Management API standard access and above can be installed". `C` [SYS] Whether the Business settings screen enforces that for a posting app is `U`.

**Option A in calls** (`I`, from [LONG] [IG-FB]; test it):
1. `GET /me/accounts?fields=id,name,access_token,tasks` with the system user token gives each Page and its Page token.
2. `GET /{page-id}?fields=instagram_business_account` gives the linked Instagram account ID. `C` for the field [IG-FB]
3. Post to the Page with the **Page token**. Post to Instagram with the system user token.

**Option B in calls:**
1. Send the browser to `https://www.facebook.com/v27.0/dialog/oauth?client_id&redirect_uri&state&config_id&response_type=code`. `C` [MANUAL] [FLB]
2. `GET /oauth/access_token?client_id&client_secret&redirect_uri&code`. `C` [MANUAL]
3. `GET /oauth/access_token?grant_type=fb_exchange_token&client_id&client_secret&fb_exchange_token` for the 60-day token. `C` [LONG]
4. `GET /me/accounts` for Page tokens. `C` [LONG]

An expired token cannot be exchanged; the user must log in again. `C` [LONG]

Refreshing a 60-day system user token: the same `fb_exchange_token` call plus `set_token_expires_in_60_days=true`, before it ends. `C` [SYS]

### Permissions to ask for

| Permission | For | |
|---|---|---|
| `pages_show_list` | Listing Pages | `C` [PAGE-FEED] |
| `pages_read_engagement` | Reading Pages; required alongside posting | `C` [PAGE-FEED] |
| `pages_manage_posts` | Posting, editing, deleting, Reels, Stories | `C` [PERM] |
| `pages_manage_engagement` | **First comment**; also Reel covers | `C` [COMMENTS] [THUMB] |
| `pages_read_user_content` | Dependency of the one above; needed to read `/feed` | `C` [PERM] [PAGE-FEED] |
| `business_management` | Needed for Stories with a business system user; default in the Pages use case | `C` [STORIES] [PAGE-APP] |
| `instagram_basic`, `instagram_content_publish` | Posting to Instagram | `C` [IG-PUB] |
| `instagram_manage_comments` | Instagram first comment | `C` [IG-COM] |
| `read_insights`, `instagram_manage_insights` | Results of posts, optional | `C` [INS] [IG-INS] |
| `ads_management`, `ads_read` | Listed as also needed for Instagram when the Page role was granted through Business Manager | `C` [IG-PUB]; needed in practice `U` |

`publish_video` is listed in the Posts guide, but its own entry says it is for **live** video. Skip it. `C!` [POSTS] [PERM]

With Facebook Login for Business, the user must grant everything asked for or the app gets nothing. `C` [FLB]

The person needs the `CREATE_CONTENT` task on the Page, and `MODERATE` for comments. `C` [PAGE-FEED] [COMMENTS]

### Redirect address

- Must match an entry in "Valid OAuth redirect URIs" exactly, including query parameters; `state` is ignored in the match. Strict Mode is required. `C` [SEC]
- "Enforce HTTPS" is on by default for new apps. `C` [SEC]
- Unified Login asks for an HTTPS redirect address. `C` [UNI-START]
- `http://localhost` is reported to work only while the app is in Development mode, without being listed. `S` (forum quote of a dashboard message) [LOCAL] Since Tapal needs a Live app, **plan on HTTPS**.
- A private `*.ts.net` address should work, because only the browser visits it: `I`, `U`.

### Live mode, review, verification

| Question | Answer | |
|---|---|---|
| Own Page and own account: App Review? | No. "My app is only for a business I own or manage": Standard Access, not required | `C` [IG-REV] |
| Business Verification? | Not needed if only people with a role on the app use it | `C` [BV] |
| Are Development-mode posts public? | **No.** Test posts "can only be seen by role users", and become visible to others after going Live | `C` [MODES] |
| What does publishing the app need? | Icon (512 to 1024 px, under 5 MB), privacy policy URL, data deletion URL | `C` [PAGE-APP] |
| Can it go Live without verification or review? | Pages disagree, see below | `C!` |

Conflicts about going Live:
- The Instagram app guide says a **verified** business is needed before you can publish the app. `C` [IG-APP]
- The Business Verification page says it is not needed for role users. `C` [BV]
- The Login for Business FAQ says Advanced Access to `public_profile` is required before going live. `C` [FLB]
- The release page says Business-type apps "do not have app modes and rely exclusively on access levels". `C` [REL]

This is the most important phase 0 test. The Postiz docs say to set the app Live for visibility, and that personal use does not need the advanced permissions. `S` [POSTIZ]

### Token and app death

- App with no calls, logins or webhooks for 90 days may become Inactive: **all its tokens are invalidated**. `C` [STATES] A weekly token check prevents this for a rarely used install.
- Data access normally ends after 90 days without user activity, but `pages_manage_posts`, `pages_manage_engagement`, `pages_read_engagement`, `pages_read_user_content` and `pages_show_list` are exempt. The `instagram_*` permissions are **not** on the exempt list. `C` [DATA] So option B may need a new Instagram login every 90 days: `I`.
- A password change, removing the app, or losing the Page role also ends tokens. `C` [ERR]
- Tokens vary in length; do not cap the column. `C` [UNI-AUTH]

## 2. Facebook Pages

All calls use a **Page token** on `https://graph.facebook.com/v27.0`.

| Type | Calls, in order | Result |
|---|---|---|
| Text | `POST /{page}/feed` `message` | `id` |
| Link | `POST /{page}/feed` `message`, `link` | `id` |
| One photo | `POST /{page}/photos` file or `url`, `caption`, `alt_text_custom` | `id`, `post_id` |
| Several photos | For each: `POST /{page}/photos` `published=false`. Then `POST /{page}/feed` `message`, `attached_media[n]={"media_fbid":"ID"}` | `id` |
| Video | Upload, then `POST /{page}/videos` | `id` (video) |
| Reel | `POST /{page}/video_reels` start; upload; same endpoint finish | `video_id` at start, `success` at finish |
| Photo Story | `POST /{page}/photos` `published=false`; `POST /{page}/photo_stories` `photo_id` | `post_id` |
| Video Story | `POST /{page}/video_stories` start; upload; same endpoint finish | `video_id`, then `post_id` |

All `C`: [PAGE-FEED] [PAGE-PHOTOS] [VID-PUB] [REELS] [STORIES]

There is no organic carousel type as on Instagram. Several photos make an album-style post. `child_attachments` makes a multi-link post with 2 to 5 cards. `C` [PAGE-FEED]

### Text and link
- One of `message` or `link` is required. `C` [PAGE-FEED]
- If the viewer or app cannot see the `link` address, the post fails. `C` [PAGE-FEED]
- Preview comes from the linked page. Overriding `name`, `description`, `picture` or `thumbnail` works only for links the Page **owns** (`ownership_permissions{can_customize_link_posts}`). `C` [PAGE-FEED]
- Text limit 63,206 characters: not found in the API docs. `U`
- Page mentions: `@[page-id]` in `message`. `C` [PAGE-FEED] The Page Mentioning feature is named for comments. `C` [COMMENTS]

### Photos
- JPEG, BMP, PNG, GIF, TIFF; 10 MB at most; PNG recommended under 1 MB. `C` [PAGE-PHOTOS]
- Animated photos are not supported. `C` [PHOTO]
- `caption` is the text. `message` and `name` are deprecated on this endpoint. `C` [PAGE-PHOTOS]
- Unpublished photos are deleted after about 24 hours. `C` [PAGE-PHOTOS]
- `temporary=true` is needed only for Facebook's own scheduled posts. `C` [PAGE-PHOTOS]
- Most photos in one post: not documented. `U` (Third parties say 10 or 20 and disagree.) Suggest a cap of 10 until tested.

### Video
- Containers accepted: mp4, mov, m4v, avi, mkv and many older formats; 9:16 or 16:9; AAC, 48 kHz, up to 256 kbps. `C` [VID-REF] WebM is not listed.
- Largest size and length: not in the API docs. `U` One vendor says 10 GB and 4 hours. `S` [AYR]
- Documented upload: `POST /{app-id}/uploads?file_name&file_length&file_type=video/mp4`, then `POST /upload:{session}` with headers `Authorization: OAuth TOKEN`, `file_offset: 0` and the bytes, which returns `h`. Then `POST /{page}/videos` with `fbuploader_video_file_chunk=h`, `title`, `description`. `C` [VID-PUB]
- That upload is documented with a **User** token, not a Page token, and only for mp4 among videos. `C` [UPLOAD] With a system user token: `U`.
- Resume: `GET /upload:{session}` returns `file_offset`. `C` [UPLOAD]
- `file_type` takes only pdf, jpeg, jpg, png and mp4. **MOV is not listed**, so Tapal sends MOV only as a Reel or Story. How long the handle `h` lives is not documented. `C` [UPLOAD], read 2026-12-23
- `GET /debug_token` wants an app token or an app developer's user token. A system user is not mentioned. `C` (read 2026-12-23) Tapal asks anyway and goes on without an answer.
- Also on the endpoint: `source` (one multipart file), `file_url`, `upload_phase` start/transfer/finish/cancel, `thumb`, `published`. `C` [PAGE-VIDEOS]

### Reels

| | |
|---|---|
| Length | 3 to 90 s |
| Shape | 9:16. An error text elsewhere allows 16:9 to 9:16 |
| Size in pixels | 1080 x 1920 recommended, 540 x 960 at least |
| Frame rate | 24 to 60 fps, fixed |
| Format | mp4 recommended; H.264, H.265, VP9, AV1; AAC-LC 48 kHz stereo, 128 kbps or more |
| Limit | **30 API Reels per 24 hours** |

`C` [REELS]. File size limit: not documented; one vendor says 2 GB. `S` [AYR]

1. `POST /{page}/video_reels` `upload_phase=start` returns `video_id`, `upload_url`.
2. `POST {upload_url}` with headers `Authorization: OAuth TOKEN`, `offset: 0`, `file_size: N` and the bytes. Or header `file_url` instead.
3. Optional cover: `POST /{video-id}/thumbnails` with file `source`, `is_preferred=true`, 10 MB at most. `C` [THUMB] Documented for videos already tied to a Page; whether it works before finish is `U`.
4. `POST /{page}/video_reels` `upload_phase=finish`, `video_id`, `video_state=PUBLISHED`, `description`; optional `title`, `place`, `is_ai_generated`, `targeting`, `feed_targeting`. `C` [REELS] [PAGE-REELS]

### Stories
- No caption, link or alt text parameter is documented. `C` [STORIES]
- Photo: same formats, 10 MB. Video: 9:16, at least 540 x 960, 3 s or more, and **60 s at most**. The table on that page says 90 s, but the limits section says a video story cannot exceed 60 s. `C!` [STORIES]
- A photo or video already used in a published post cannot be used. Upload it again. `C` [STORIES]
- Video finish call takes `is_ai_generated`; the photo call does not list it. `C` [STORIES]

## 3. Instagram

Business or Creator accounts only. Always two steps: container, then publish. `{ig}` is the Instagram account ID.

1. `POST /{ig}/media` returns the container `id`.
2. `GET /{container}?fields=status_code,status` until `FINISHED`.
3. `POST /{ig}/media_publish` `creation_id={container}` returns the media `id`.
4. `GET /{media}?fields=permalink`.

`C` [IG-PUB] [IG-MEDIA] [IG-NODE]

| Type | Container parameters |
|---|---|
| Text or link only | **Not possible**; every type needs media |
| One image | `image_url`, `caption`, `alt_text`, `user_tags`, `location_id`, `collaborators` |
| One video | There is no plain feed video: use `media_type=REELS` |
| Reel | `media_type=REELS`, `video_url` **or** `upload_type=resumable`; `caption`, `share_to_feed`, `cover_url`, `thumb_offset`, `collaborators`, `user_tags`, `location_id`, `audio_name`, `trial_params` |
| Image Story | `media_type=STORIES`, `image_url`, `user_tags` |
| Video Story | `media_type=STORIES`, `video_url` or `upload_type=resumable`, `user_tags` |
| Carousel | Per item: `is_carousel_item=true` with `image_url` and `alt_text`, or `media_type=VIDEO` with `video_url` or resumable. Then `media_type=CAROUSEL`, `children=id,id`, `caption`, `collaborators`, `location_id` |

`C` [IG-MEDIA] [IG-RES]. The one-video row is `I`: the reference lists only CAROUSEL, REELS and STORIES as `media_type`, and VIDEO only appears for carousel items.

### Limits

| | Image | Reel | Story image | Story video |
|---|---|---|---|---|
| Format | JPEG only (no MPO, JPS) | MOV, MP4; H.264 or HEVC; AAC | JPEG | as Reel |
| Size | 8 MB | 300 MB | 8 MB | 100 MB |
| Length | | 3 s to 15 min | | 3 to 60 s |
| Shape | 4:5 to 1.91:1 | 0.01:1 to 10:1; 9:16 advised | 9:16 advised | 0.1:1 to 10:1; 9:16 advised |
| Width | 320 to 1440 (scaled for you) | 1920 at most | | 1920 at most |
| Frame rate | | 23 to 60 | | 23 to 60 |
| Bit rate | | 25 Mbps video, 128 kbps audio | | same |

`C` [IG-MEDIA]. Video also needs the moov atom at the front and no edit lists. `C` [IG-MEDIA] A file that breaks this fails during processing, so Tapal should check it on upload.

- Caption: 2,200 characters, 30 hashtags, 20 @ mentions. Not on carousel items. `C` [IG-MEDIA]
- Carousel: **2 to 20 items**, images and videos mixed; Reels not allowed. `C` [IG-PUB] [IG-MEDIA], minimum from [IG-ERR] The error table still says "no more than 10" (subcode 2207028). `C!` [IG-ERR] Use 20 and handle the error.
- All carousel images are cropped to the shape of the **first** one, 1:1 by default. `C` [IG-PUB] Warn when shapes differ.
- Separate limits for carousel videos: not documented. `U`
- 3:4 images: outside the documented range. `C` [IG-MEDIA] Crop or refuse.
- Stories: no link, poll or location stickers; mentions through `user_tags` only. Gone after 24 hours. `C` [IG-MEDIA]
- Containers end after 24 hours, 400 containers per 24 hours. `C` [IG-MEDIA]
- Media addresses should use ASCII characters only. `C` [IG-MEDIA]

## 4. Alt text

| | Facebook | Instagram |
|---|---|---|
| Parameter | `alt_text_custom` | `alt_text` |
| Endpoint | `POST /{page}/photos` | `POST /{ig}/media` |
| Longest | **Not documented** (Buffer uses 1,000 `S` [BUF]) | **1,000 characters** |
| One image | Yes | Yes |
| Several images | Yes, on each photo upload `I` | Yes, on each **item** container, not on the carousel container |
| Video, Reel | No parameter for a description | No |
| Story | Photo upload accepts it; whether the Story uses it is `U` | No |
| Carousel video | n/a | No ("for image posts only") |
| Change after posting | **No**: updating a Photo is not supported | **No**: updating media only turns comments on or off |
| Read back | `GET /{photo}?fields=alt_text,alt_text_custom` | `GET /{media}?fields=alt_text` |

`C` [PAGE-PHOTOS] [PHOTO] [IG-MEDIA] [IG-NODE] unless marked.

- On Facebook, `alt_text` is the resulting description and `alt_text_custom` is the user's. Only the second can be written. `C` [PHOTO]
- Nothing in the docs lets you add alt text to a link preview or link `thumbnail`. `C` [PAGE-FEED]
- Facebook video has `POST /{video-id}/captions`: an SRT file named like `name.en_US.srt`, 200 KB at most. This is the accessible option for video. `C` [CAPTIONS]
- `POST /{page}/videos` lists `edit_description_spec`, for screen readers and burned-in text. Too thinly documented to use. `C` [PAGE-VIDEOS]
- To correct alt text the user must edit it in the app itself, or delete the post and post again.

## 5. Public link or direct upload

| Media | Direct | Public link |
|---|---|---|
| Facebook photo, Reel, Story, video, Reel cover | Yes | Also possible, not needed |
| Instagram image, any kind | **No** | **Required** |
| Instagram Reel, Story video, carousel video | Yes, `upload_type=resumable` | Also possible |
| Instagram Reel cover | **No**: `cover_url` only | Required. `thumb_offset` (milliseconds) picks a frame without any link |

`C` [PAGE-PHOTOS] [REELS] [STORIES] [THUMB] [IG-MEDIA] [IG-RES]

- Instagram direct upload: create the container with `upload_type=resumable`, then `POST https://rupload.facebook.com/ig-api-upload/v27.0/{container}` with headers `Authorization: OAuth TOKEN`, `offset`, `file_size` and the bytes. `C` [IG-RES]
- It needs Facebook Login for Business (so options A to D, not Instagram Login). `C` [IG-RES] A plain system user token is `U`.
- Its optional Reel parameters: `audio_name`, `caption`, `collaborators`, `cover_url`, `is_ai_generated`, `location_id`, `thumb_offset`, `user_tags`. Nothing is said about options for Stories and carousel items. The answer that creates the container has the upload address in `uri`. `C` [IG-RES], read again 2026-12-24
- Resume from `video_status.uploading_phase.bytes_transferred`. `C` [IG-RES]
- **Catch:** the direct upload page lists its optional Reel parameters and says "Other parameters are not supported". `share_to_feed` and `trial_params` are not on that list. `C` [IG-RES] So a Reel using "show in feed: off" or trial may have to go through the public link. Test.
- Meta fetches the file when the container is made; it must be public "at the time of the attempt". `C` [IG-PUB] Keep it public until `FINISHED`.
- For Facebook `file_url`, a robots.txt that blocks `facebookexternalhit/1.1` makes it fail. `C` [REELS] Do not serve a blocking robots.txt on the media port.

## 6. Other options

| Option | Facebook | Instagram |
|---|---|---|
| First comment | `POST /{post-id}/comments` `message`, or a photo by `source` or `attachment_url`; `pages_manage_engagement` `C` [OBJ-COM] | `POST /{media}/comments` `message`; `instagram_manage_comments` `C` [IG-COM]. Comments on Stories: `U` |
| Collaborators | Reels only: `POST /{video}/collaborators` `target_id={page}`, 10 invites per 24 h `C` [REELS] | `collaborators`, 3 usernames; image, Reel, carousel; not Stories `C` [IG-MEDIA]. Another page says 5 `C!` [IG-COL] |
| Tag people | `tags` with user IDs, and only with `place` `C` [PAGE-FEED] | `user_tags=[{username,x,y}]`; x and y (0 to 1) required on images, optional on Stories, not for video `C` [IG-MEDIA] |
| Location | `place` = Page ID that has an address `C` [PAGE-FEED] [REELS] | `location_id` = Page ID with location data; not on carousel items `C` [IG-MEDIA]. Finding one needs the Pages Search API |
| Cover | `POST /{video}/thumbnails` file `C` [THUMB] | `cover_url` wins over `thumb_offset` `C` [IG-MEDIA] |
| Show Reel in feed | none | `share_to_feed` `C` [IG-MEDIA] |
| Audio | none found for a direct parameter | `audio_name` renames original audio once `C` [IG-MEDIA]; `audio_configuration={"audio_id","audio_volume","video_volume"}` adds a track found through `GET /ig_audio` `C` [IG-AUD] |
| AI label | `is_ai_generated` when creating Reels and video Stories; on existing posts through `POST /{post-id}` from v27.0. Not listed when creating feed or photo posts `C` [REELS] [STORIES] [V27] | `is_ai_generated=true`; on the carousel container only, an error on items `C` [IG-PUB] |
| Labels, read again 2026-12-24 | `is_ai_generated` belongs to the finish call of Reels and video Stories `C` [REELS] [STORIES] | `is_paid_partnership=true` works alone, without sponsors. Not in the list for direct uploads. Stories: neither label is mentioned `U`. `share_to_feed` has no documented default `C` [IG-PUB] [IG-RES] [IG-MEDIA] |
| Paid partnership | `sponsor_id`, `sponsor_relationship` on photos and videos `C` [PAGE-PHOTOS] | `is_paid_partnership`; `branded_content_sponsor_ids`, 2 at most; not with Instagram Login `C` [IG-PUB] |
| Audience | `targeting` (limits who can see), `feed_targeting` (hint); needs location keys `C` [PAGE-FEED] | none |
| Link button | `call_to_action` on link posts `C` [PAGE-FEED] | none |
| Trial Reel | none | `trial_params={"graduation_strategy":"MANUAL"\|"SS_PERFORMANCE"}` `C` [IG-PUB] |
| Poll, question | none for Pages in these docs | `poll_attachment` (2 to 4 options of 25 characters, 200 characters of JSON in all), or `is_comment_prompt_used`; need a caption; not Stories `C` [IG-ADD] |
| Comments off | not found | `POST /{media}` `comment_enabled=false`, after publishing `C` [IG-NODE] |
| Delete | `DELETE /{post-id}` `C` [POSTS] | `DELETE /{media}` with `instagram_manage_contents`; only listed for Facebook Login `C` [IG-NODE] |
| Edit text | `POST /{post-id}` `message`, only for posts made by the same app `C` [POSTS] | Not possible `C` [IG-NODE] |

**Native scheduling.** Facebook: `published=false`, `scheduled_publish_time`, and for photos `unpublished_content_type=SCHEDULED`. At least 10 minutes ahead. The longest is 30 days in the guide and 75 days in the reference `C!` [POSTS] [PAGE-FEED]; Reels 29 days `C` [REELS]; videos 6 months `C` [PAGE-VIDEOS]. Instagram has no such parameter. `C` [IG-MEDIA] Tapal should not use it by default, though it is the only way a Facebook post could go out with the machine switched off.

**Worth offering:** first comment, alt text, Reel cover, share to feed, collaborators, AI label, paid partnership label. **Skip:** targeting, people tags on Facebook, call to action, audio search, polls.

## 7. Limits, polling, errors

### Limits

| | |
|---|---|
| Instagram posts | 100 per 24 h in the guide; 50 in the publish and limit references and in the carousel section `C!` [IG-PUB] [IG-MP] [IG-LIM]. A carousel counts as one |
| Check it | `GET /{ig}/content_publishing_limit?fields=quota_usage,config` returns `config.quota_total`. **Read the number; never hard-code it** `C` [IG-LIM] |
| Instagram containers | 400 per 24 h `C` [IG-MEDIA] |
| Instagram calls | 4,800 x impressions per 24 h `C` [RATE] |
| Facebook Reels | 30 per 24 h `C` [REELS] |
| Facebook Page calls | 4,800 x engaged users per 24 h with a Page or system user token `C` [RATE]. The minimum for a quiet Page is not stated `U` |
| Usage headers | `X-Business-Use-Case-Usage` (with `estimated_time_to_regain_access`, in minutes) and `X-App-Usage` `C` [RATE] |

### Polling

- **Instagram:** `status_code` is `IN_PROGRESS`, `FINISHED`, `PUBLISHED`, `ERROR` or `EXPIRED`. When it is `ERROR`, `status` holds the error subcode. Meta advises once a minute for 5 minutes at most. `C` [IG-PUB] [IG-CON] A 15-minute Reel may need longer, so start early: `I`.
- **Facebook video:** `GET /{video}?fields=status` returns `video_status` (`uploading`, `upload_complete`, `processing`, `ready`, `error`, `expired`, `upload_failed`) and `uploading_phase`, `processing_phase`, `publishing_phase` (with `publish_status`). `C` [REELS] The byte count is spelt `bytes_transfered` here and `bytes_transferred` for Instagram. Phase status appears as both `complete` and `completed`; accept both. `C` [REELS] [IG-RES]

### Error table

Shape: `error{message, type, code, error_subcode, is_transient, error_user_title, error_user_msg, fbtrace_id}`. `type` is `OAuthException` for almost everything: **decide by code and subcode**, never by type. `C` for the fields [ERR] [IG-ERR]; the advice is `I`.

"Not posted" below is my reading: Meta explains the errors but never promises that nothing was posted.

| Code | Meaning | Tapal should |
|---|---|---|
| 190; 102; subcodes 458, 460, 463, 467 | Token ended or revoked `C` [ERR] | Fail: Reconnect |
| 190 / 459, 464 | Facebook wants the person to log in there `C` [ERR] | Fail: open Facebook, then reconnect |
| 190 / 492 | No role on the Page any more `C` [ERR] | Fail: fix the role |
| 190 / 2069032 | A Page token is needed `C` [PAGE-ERR] | Bug in Tapal |
| 3, 10, 200 to 299, 283 | Permission missing `C` [ERR] [PAGE-PHOTOS] | Fail: Reconnect with permissions |
| 4, 17, 32, 341, 613, 80001, 80002 | Rate limit `C` [RATE] [ERR] | Wait, retry later. **Except 4 / 2207051** |
| 4 / 2207051 | Instagram suspects spam `C` [IG-ERR] | Fail. Do not retry |
| 368 | Blocked for policy reasons `C` [ERR] | Fail. Do not retry quickly |
| 9 / 2207042 | Instagram daily limit `C` [IG-ERR] | Wait for the next day |
| 506 | Same text posted twice in a row `C` [ERR] | Fail; after an `unknown`, a strong hint that the first one worked `I` |
| 100, 324, 1609005, 1363040, 1363127 to 1363129 | Bad parameter, image, link or video `C` [PAGE-PHOTOS] [ERR] [REELS] | Fail: show `error_user_msg` |
| 389, 6000, 6001, 382 | Video fetch or upload trouble `C` [PAGE-VIDEOS] | Retry the upload |
| 25 / 2207050 | Instagram account restricted `C` [IG-ERR] | Fail: open the app |
| 9007 / 2207027 | Media not ready `C` [IG-ERR] | Keep polling |
| 24 / 2207008 | Container missing or ended `C` [IG-ERR] | Retry 1 or 2 times within 2 minutes, then make a new container, **after checking it was not published** |
| 24 / 2207006 | Media not found; perhaps permission or token `C` [IG-ERR] | New container |
| -2 / 2207003, 2207020; 9004 / 2207052 | Meta could not fetch the file `C` [IG-ERR] | Check the public link, retry the container |
| 36000 to 36004, 352 | Size, format, shape, caption `C` [IG-ERR] | Fail: fix the post |
| -1 / 2207001, 2207032, 2207053 | Server or upload error `C` [IG-ERR] | On `/media`: retry. On `/media_publish`: **ambiguous** |
| 1, 2; any 5xx; timeout; dropped connection | Unclear. Meta says wait and retry `C` [ERR] | On upload or container: retry. On the final call: **ambiguous**, check first |

### Partial success on Instagram

`media_publish` can return an `id` **and** `config_issue`: `CAPTION_NOT_ATTACHED` or `USER_TAGGING_FAILURE`. The post is live without its caption or tags. `C` [IG-MP] Mark it `published` with a warning. Captions cannot be edited through the API, so tell the user to fix it in the app.

### After a timeout: did it go out?

Neither platform documents an idempotency key. The fix is to have an ID saved before the final call.

| Post | Check |
|---|---|
| Instagram, all types | `GET /{container}?fields=status_code`. `PUBLISHED`: it went out `C` [IG-CON]. `EXPIRED`: never published within 24 h `C` [IG-CON]. `ERROR`: failed. `FINISHED`: not published yet, or still being handled: wait a few minutes and ask again `I` |
| ...and its link | The container does not return the media ID `C` [IG-CON]. Read `GET /{ig}/media?fields=id,caption,permalink,timestamp`, or `/{ig}/stories` for Stories, and match caption and time `C` [IG-MEDIA] [IG-ST] |
| Facebook Reel | `GET /{video}?fields=status`: `publishing_phase.publish_status` is `published` `C` [REELS] |
| Facebook video Story | Same, on its `video_id` `C` [STORIES] |
| Facebook photo Story | `GET /{page}/stories` and match `media_id` to the photo ID `C` [STORIES] |
| Facebook text, link, photos | `GET /{page}/feed?fields=id,message,created_time,is_published,permalink_url,application`: match text, time and app. For photos, also match attached photo IDs `I`. No ID exists beforehand, so a miss is weak evidence |
| Facebook video | The finish call returns the ID; without it, look in `/{page}/feed` `I` |

Is publishing the same Instagram container twice harmless? Not documented. `U` Never do it while the status is unclear.

**Idea to test (`U`):** create every Facebook text, link and photo post with `published=false`, save its ID, then publish it with `POST /{post-id}` `is_published=true`. The update endpoint lists `is_published`. `C` [PAGE-POST] If that works for ordinary posts, Facebook gets the same safe two steps as Instagram, and the blind spot above disappears.

## 8. Corrections to PLAN.md

I compared this with the uncommitted PLAN.md as it was at the end of the research.

**Wrong**
1. Instagram "10 per carousel": the limit is **20**. [IG-PUB]
2. Alt text: "No platform is known to allow a fix after posting, except Facebook". Facebook's API does not allow it either. [PHOTO]
3. `INSTAGRAM_APP_ID` / `INSTAGRAM_APP_SECRET`: remove. New apps cannot use Instagram Login, and the replacement uses the Meta app ID and secret. [IG-MIG] [UNI-AUTH] Add a login configuration ID (`config_id`, not a secret) if option B is built.
4. Risk "Postiz users report that new Meta apps force a Unified login": it is no longer a rumour. Meta's docs say so. [IG-MIG]
5. "Facebook ... text 63,206": not in the API docs. Mark it (test).

**Incomplete**
6. Redirect row for Facebook and Instagram: HTTPS in practice. Localhost is only reported to work in Development mode.
7. Facebook Reels: 30 per 24 hours. Instagram: 50 or 100, read from the API.
8. Facebook Stories: video 60 s at most, no text.
9. Instagram direct video: does not list `share_to_feed`. A custom Reel cover always needs the public link.
10. `unknown` for Facebook: Reels and Stories can be checked exactly; only text, link and photo posts need the feed search.
11. Options table: add AI label and paid partnership for Instagram, AI label for Facebook Reels and video Stories, Reel cover for Facebook.
12. Alt text table, Facebook limit: not documented; Tapal's 1,000 matches what Buffer uses.

**Missing**
13. Partial success (`config_issue`): a live post without its caption.
14. A 90-day idle app loses all tokens. Check tokens weekly.
15. Permissions `pages_manage_engagement` and `instagram_manage_comments` for first comments. Asking later means connecting again.
16. Graph API version: warn before it ends, as already planned for LinkedIn.
17. First image decides the crop for an Instagram carousel.
18. moov atom and edit list check for Instagram video.
19. Two-factor login and Page Publishing Authorization can block Instagram posting if the linked Page requires them. [IG-MEDIA]

**Right, now confirmed:** Development-mode posts are hidden; own-account use needs no review; Instagram images need a public JPEG; Reels on Facebook 3 to 90 s; Instagram alt text 1,000 characters.

## 9. Still unconfirmed: phase 0 tests

1. Can a new app with only your own Page go Live without a verified business? Can a logged-out person then see the post?
2. System user token: `/me/accounts`, a Page post, an Instagram image, and a direct Instagram video upload.
3. If 2 fails: Login for Business when app, Page and Instagram account are all in **one** portfolio.
4. `published=false`, then `is_published=true`, on text, link and photo posts.
5. `alt_text_custom`: the longest accepted; does it show on multi-photo posts and Stories?
6. Most photos in one Facebook post; longest text; largest video.
7. Direct Instagram Reel with `share_to_feed=false`.
8. `config.quota_total`: 50 or 100?
9. Does Facebook accept a `*.ts.net` redirect address?
10. Setting a Reel cover before the finish call.

## 10. Sources

Meta (all read 2026-12-22):

- [CHG] https://developers.facebook.com/documentation/development/graph-api/changelog
- [V27] https://developers.facebook.com/documentation/development/graph-api/changelog/version27.0
- [V26] https://developers.facebook.com/documentation/development/graph-api/changelog/version26.0
- [MODES] https://developers.facebook.com/documentation/development/build-and-test/app-modes
- [STATES] https://developers.facebook.com/documentation/development/create-an-app/app-dashboard/app-states
- [REL] https://developers.facebook.com/documentation/development/release
- [BV] https://developers.facebook.com/documentation/development/release/business-verification
- [PERM] https://developers.facebook.com/documentation/development/permissions
- [FLB] https://developers.facebook.com/documentation/facebook-login/facebook-login-for-business
- [MANUAL] https://developers.facebook.com/documentation/facebook-login/guides/advanced/manual-flow
- [LONG] https://developers.facebook.com/documentation/facebook-login/guides/access-tokens/get-long-lived
- [TOK] https://developers.facebook.com/documentation/facebook-login/guides/access-tokens
- [DATA] https://developers.facebook.com/documentation/facebook-login/auth-vs-data
- [SEC] https://developers.facebook.com/documentation/facebook-login/security
- [SYS] https://developers.facebook.com/docs/business-management-apis/system-users/install-apps-and-generate-tokens
- [POSTS] https://developers.facebook.com/documentation/pages-api/posts
- [PAGE-APP] https://developers.facebook.com/documentation/pages-api/create-an-app
- [PAGE-ERR] https://developers.facebook.com/documentation/pages-api/error-codes
- [COMMENTS] https://developers.facebook.com/documentation/pages-api/comments-mentions
- [PAGE-FEED] https://developers.facebook.com/docs/graph-api/reference/page/feed
- [PAGE-PHOTOS] https://developers.facebook.com/docs/graph-api/reference/page/photos
- [PAGE-VIDEOS] https://developers.facebook.com/docs/graph-api/reference/page/videos
- [PAGE-REELS] https://developers.facebook.com/docs/graph-api/reference/page/video_reels
- [PAGE-POST] https://developers.facebook.com/docs/graph-api/reference/page-post
- [PHOTO] https://developers.facebook.com/docs/graph-api/reference/photo
- [THUMB] https://developers.facebook.com/docs/graph-api/reference/video/thumbnails
- [CAPTIONS] https://developers.facebook.com/docs/graph-api/reference/video/captions
- [OBJ-COM] https://developers.facebook.com/docs/graph-api/reference/object/comments
- [ERR] https://developers.facebook.com/docs/graph-api/guides/error-handling
- [RATE] https://developers.facebook.com/docs/graph-api/overview/rate-limiting
- [REELS] https://developers.facebook.com/documentation/video-api/guides/reels-publishing
- [STORIES] https://developers.facebook.com/documentation/video-api/page-stories-api
- [VID-PUB] https://developers.facebook.com/documentation/video-api/guides/publishing
- [VID-OV] https://developers.facebook.com/documentation/video-api/overview
- [VID-REF] https://developers.facebook.com/documentation/video-api/reference
- [UPLOAD] https://developers.facebook.com/documentation/video-api/graph-api/guides/upload
- [IG-PUB] https://developers.facebook.com/documentation/instagram-platform/content-publishing
- [IG-RES] https://developers.facebook.com/documentation/instagram-platform/content-publishing/resumable-uploads
- [IG-AUD] https://developers.facebook.com/documentation/instagram-platform/content-publishing/audio-api
- [IG-ADD] https://developers.facebook.com/documentation/instagram-platform/content-publishing/caption-add-ons
- [IG-MEDIA] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media
- [IG-MP] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media_publish
- [IG-LIM] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/content_publishing_limit
- [IG-CON] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-container
- [IG-ERR] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/error-codes
- [IG-NODE] https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media
- [IG-COM] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/comments
- [IG-COL] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/collaborators
- [IG-ST] https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/stories
- [IG-REV] https://developers.facebook.com/documentation/instagram-platform/app-review
- [IG-APP] https://developers.facebook.com/documentation/instagram-platform/create-an-instagram-app
- [IG-FB] https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-facebook-login/get-started
- [IG-MIG] https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/migration-guide
- [UNI] https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login
- [UNI-START] https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/get-started
- [UNI-AUTH] https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-unified-login/authentication
- [INS] https://developers.facebook.com/docs/graph-api/reference/insights
- [VID-INS] https://developers.facebook.com/docs/graph-api/reference/video/video_insights
- [INS-OLD] https://developers.facebook.com/documentation/pages-api/platforminsights/page/deprecated-metrics
- [IG-INS] https://developers.facebook.com/documentation/instagram-platform/reference/instagram-media/insights

Secondary:

- [POSTIZ] https://docs.postiz.com/providers/facebook.md
- [BUF] https://support.buffer.com/articles/adding-alt-text-to-your-images-Oqn4WJGS1j.md
- [AYR] https://www.ayrshare.com/docs/media-guidelines/facebook-pages.md
- [LOCAL] https://community.auth0.com/t/problems-with-facebook-login-when-testing-connection/64718 (seen only through a search summary)
