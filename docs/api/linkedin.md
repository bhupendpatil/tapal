# LinkedIn publishing APIs: what Tapal can rely on

Checked 2026-12-22 against the live LinkedIn docs (docs set `li-lms-2026-11`). Nothing was called with a real token.

Marks: **[C]** confirmed on an official LinkedIn/Microsoft page. **[3P]** third-party source only. **[U]** unconfirmed: not documented, or sources conflict. **[R]** my recommendation or inference, not a LinkedIn statement.

Source keys (each fact cites one):

| Key | URL |
|---|---|
| POSTS | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api |
| SCHEMA | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/post-api-schema |
| IMAGES | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api |
| VIDEOS | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api |
| DOCS | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/documents-api |
| MULTI | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/multiimage-post-api |
| POLL | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/poll-post-api |
| ARTICLE | https://learn.microsoft.com/en-us/linkedin/marketing/integrations/ads/advertising-targeting/version/article-ads-integrations |
| CELEB | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/celebration-post-api |
| LITTLE | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/little-text-format |
| COMMENTS | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/comments-api |
| SOCMETA | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/social-metadata-api |
| TYPEAHEAD | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-atmention-search-api |
| UGC | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/ugc-post-api (legacy API) |
| ASSETS | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/vector-asset-api (legacy API) |
| CONTENTMIG | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/contentapi-migration-guide |
| VERSION | https://learn.microsoft.com/en-us/linkedin/marketing/versioning |
| MIGR | https://learn.microsoft.com/en-us/linkedin/marketing/integrations/migrations |
| CHANGES | https://learn.microsoft.com/en-us/linkedin/marketing/integrations/recent-changes |
| ERRMKT | https://learn.microsoft.com/en-us/linkedin/marketing/error-responses |
| ERRGEN | https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/error-handling |
| RATE | https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/rate-limits |
| OAUTH | https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow |
| NATIVE | https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow-native |
| REFRESH | https://learn.microsoft.com/en-us/linkedin/shared/authentication/programmatic-refresh-tokens |
| SAMPLE | https://learn.microsoft.com/en-us/linkedin/shared/authentication/sample-applications |
| ACCESS | https://learn.microsoft.com/en-us/linkedin/shared/authentication/getting-access |
| INCR | https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| CMOVER | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/community-management-overview |
| CMREVIEW | https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review |
| STORAGE | https://learn.microsoft.com/en-us/linkedin/marketing/data-storage-requirements |
| SHARE | https://learn.microsoft.com/en-us/linkedin/consumer/integrations/self-serve/share-on-linkedin |
| OIDC | https://learn.microsoft.com/en-us/linkedin/consumer/integrations/self-serve/sign-in-with-linkedin-v2 |
| PROFILE | https://learn.microsoft.com/en-us/linkedin/shared/integrations/people/profile-api |
| ACL | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-access-control-by-role |
| ORG | https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-lookup-api |
| HELPPOST | https://www.linkedin.com/help/linkedin/answer/a528176 |
| HELPAPP | https://www.linkedin.com/help/linkedin/answer/a548360 |
| HELPC2PA | https://www.linkedin.com/help/linkedin/answer/a6282984 (read through search results only) |
| POSTIZ | https://raw.githubusercontent.com/gitroomhq/postiz-app/main/libraries/nestjs-libraries/src/integrations/social/linkedin.provider.ts |
| POSTIZDOC | https://docs.postiz.com/providers/linkedin |
| OT403 | https://opentweet.io/answers/linkedin-api-403-on-rest-posts |
| OTTEXT | https://opentweet.io/answers/linkedin-api-post-truncated-parentheses |
| OTMENTION | https://opentweet.io/answers/how-to-mention-someone-with-the-linkedin-api |
| BUNDLE | https://bundle.social/blog/linkedin-api-post-profiles-company-pages |
| ZERNIO | https://docs.zernio.com/platforms/linkedin |
| AYR | https://www.ayrshare.com/docs/apis/post/social-networks/linkedin.md |
| MAKE | https://community.make.com/t/403-permissions-error-linkedin-repost-like-commenting/88270 |
| DEVTO | https://dev.to/nicolasai/posting-to-linkedin-from-nodejs-7-api-quirks-that-burned-me-5885 |

## Read again 2026-12-28

- [C] API terms 3.1 forbid using the API "to automate posting". Whether planning your own posts counts is not said. The guide tells users.
- [C] 202611 is still the newest version, and ends 2027-11-16.
- [C] Covers: JPG or PNG up to 2 MB (help a424737, for ads). [U] For normal posts. Tapal keeps to it.
- [U] Whether a profile may ask if its PDF is ready. Tapal asks, and only waits if it is refused.
- [C] Access requests can take up to 30 business days.

### Link cards, polls and results (version 202611)

- [C] Link: `source` and `title` (under 400 characters) are required, `description`, `thumbnail` (an image URN) and `thumbnailAltText` are optional. LinkedIn does not read the page. ARTICLE. Its samples of a link post that was read back show no `thumbnail`, so Tapal looks for one by text plus address or title. [U] A size limit for the picture; Tapal keeps to 2 MB.
- [C] Poll: unchanged from section 2. `w_member_social` and `w_organization_social` are both listed. POLL. [U] With a self-service app, and with empty commentary.
- [C] Results of a Page: `GET /rest/organizationalEntityShareStatistics?q=organizationalEntity&organizationalEntity={URN}&shares=List({URN})`, or `ugcPosts=` for a ugcPost. Counts impressions, likes, comments, shares and clicks, organic only, from the last 12 months. No saves. Likes can be below 0. A post that is missing from the answer has 0 for everything. https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/share-statistics
- [C] It needs `rw_organization_admin`, which the Page login already asks for, and the role ADMINISTRATOR. Someone who may only post gets no results.
- [R] The ugcPost sample still uses `ugcPosts[0]=`, the form of protocol 1.0. Tapal sends protocol 2.0, where it is `List(...)`. https://learn.microsoft.com/en-us/linkedin/shared/api-guide/concepts/protocol-version [U] on a real Page.
- [C] Results of a profile: `memberCreatorPostAnalytics` needs `r_member_postAnalytics`, which comes only with the Community Management API. A self-service app gets `profile`, `email` and `w_member_social`, so there are none. https://learn.microsoft.com/en-us/linkedin/marketing/community-management/members/post-statistics INCR, ACCESS
- [C] Reporting data of a Page may be kept for one year. STORAGE

## Read again 2026-12-24, for the setup steps in the guide

- [C] Create an app: App name, LinkedIn Page, Privacy policy URL, Upload a logo, terms, **Create app**. Which fields are optional is not said. https://www.linkedin.com/help/linkedin/answer/a1667239
- [C] Verify: **Settings**, **Verify**, **Generate URL**, **Copy URL**, **I'm done**. The link lasts 30 days. https://www.linkedin.com/help/linkedin/answer/a1665329 Only a super admin can approve, and it cannot be undone. https://www.linkedin.com/help/linkedin/answer/a1669245
- [C] HELPAPP: "API Products available to individual developers must have a default page associated with them". It does not say which products beyond the Member Data Portability API, so whether a default page is enough for posting is [U].
- [C] A Page is free and cannot be made on Android. https://www.linkedin.com/help/linkedin/answer/a543852
- [U] The words of the Community Management request form ("Direct Advertiser", "only owned and operated") are on no public page. CMREVIEW, CMOVER
- [C] Unchanged: 202611 is the newest version and ends on 2027-11-16 (MIGR); Development tier limits and 12 months (INCR); tokens of 60 days (OAUTH). No page says how long a review takes.

---

## 1. Access

### Version and headers

- [C] Latest version is **202611**; no December 2026 version is listed. VERSION
- [C] Versions are monthly and supported at least one year. Sunset dates: 202601 2027-01-15, 202602 2027-02-15, 202603 2027-03-16, 202604 2027-04-15, 202605 2027-05-15, 202606 2027-06-15, 202607 2027-07-15, 202608 2027-08-17, 202609 2027-09-15, 202610 2027-10-15, **202611 2027-11-16**. MIGR
- [C] No default version. Missing header: 400 `VERSION_MISSING`. Retired version: 426 `NONEXISTENT_VERSION`. VERSION, ERRMKT
- [C] No 2026 changelog entry found for organic post creation, images, documents or comments. 202602 added two optional video fields (`templateName`, `linkbackContext`). CHANGES (January to November 2026 read)

Every `https://api.linkedin.com/rest/...` call [C POSTS]:

```
Authorization: Bearer {token}
Linkedin-Version: 202611
X-Restli-Protocol-Version: 2.0.0
Content-Type: application/json
```

URNs in URL paths and queries must be URL-encoded. [C POSTS]

### Which product gives what

| | Personal profile | Company Page |
|---|---|---|
| Product | "Share on LinkedIn" + "Sign in with LinkedIn using OpenID Connect" | "Community Management API" |
| Approval | Self-service [C ACCESS] | Application and review [C CMREVIEW] |
| Scopes | `openid profile w_member_social` | `w_organization_social`, `r_organization_social`, `rw_organization_admin`, plus `w_organization_social_feed` for comments [C INCR] |
| Who am I | `GET https://api.linkedin.com/v2/userinfo`; `sub` [C OIDC] gives `urn:li:person:{sub}` [C SHARE points to it for the person URN; OTMENTION states the form] | `GET /v2/me` (`r_basicprofile`) gives `id` [C PROFILE] |
| Read own posts | **No.** Needs `r_member_social` | Yes, `r_organization_social` |

- [C] An app must be tied to a LinkedIn Page. The association is permanent. HELPAPP (read again 2026-12-23) names a "default page" for individuals only for the Member Data Portability API, so assume a Page of your own is needed for posting.
- [C] The person ID is unique to one app; it fails with 404 in another. Store it per app. PROFILE
- [U] Self-service `w_member_social` on the versioned `/rest/posts`: the POSTS page lists the scope, but the self-service guide (SHARE, last updated 2023) still documents only legacy `/v2/ugcPosts`. OT403 reports a text post accepted at `/rest/posts` with version 202608 on 2026-09-15 [3P]. **Use `/rest/posts`; confirm in phase 0.**

### Community Management API

- [C] Only for **registered legal organisations, for commercial use**. Needs a verified business email (personal addresses fail), legal name, registered address, website, privacy policy, and verification by a Page super admin. App name must not contain "Linked" or "In" as part of the LinkedIn name. CMREVIEW
- [C] Development tier can be requested only on a **new app with no other API product**. So the second app in PLAN.md is required, not "probable". CMOVER FAQ 4
- [C] If rejected, that app cannot reapply; create a new one. CMREVIEW
- [C] Development tier: **500 calls per app and 100 per member per 24 h**, no BATCH_GET, no webhooks, build within 12 months. Standard: no restrictions. INCR
- [C] Standard tier needs a screen recording, test credentials and a second review. The Page-management test cases include showing a member's comment on the post in the app; functions the app lacks may be noted in the recording. CMREVIEW
- [U] Whether a single-user, self-hosted, open-source tool is approved, whether Development tier may be used indefinitely for one's own Page, and what happens after 12 months.
- [3P] Review takes "a couple of weeks to a couple of months", and the form asks applicants to confirm they are not a competing scheduler. BUNDLE
- [C] The Community Management product also grants `w_member_social` and `w_member_social_feed`, so an approved Page app could serve the profile too. INCR
- **Alternative route.** [C] The Advertising API product also grants `w_organization_social`, `r_organization_social`, `rw_organization_admin` and `w_member_social`; it too needs approval. INCR. [3P] Postiz tells self-hosters to use it. POSTIZDOC. [U] Whether LinkedIn accepts it for organic-only use.

### OAuth

1. [C] `GET https://www.linkedin.com/oauth/v2/authorization` with `response_type=code`, `client_id`, `redirect_uri`, `state`, `scope` (space-separated). Refusal returns `error=user_cancelled_login` or `user_cancelled_authorize`. OAUTH
2. [C] `POST https://www.linkedin.com/oauth/v2/accessToken`, form-encoded: `grant_type=authorization_code`, `code`, `client_id`, `client_secret`, `redirect_uri`. Code lasts 30 minutes. OAUTH
3. [C] Response: `access_token`, `expires_in` (5184000 = 60 days), `scope`, and only for enabled apps `refresh_token`, `refresh_token_expires_in`. Allow 1,000+ characters per token. OAUTH

- [C] **Refresh tokens: approved Marketing Developer Platform partners only.** Access 60 days, refresh 365 days from first consent and *not extended* by refreshing. Refresh with `grant_type=refresh_token`. REFRESH
- [U] Whether Community Management Development tier gets refresh tokens. Handle it by checking whether the field is present.
- [C] Without one, "reconnect" is quick: if the browser is still logged in to LinkedIn and the current token has not expired, the consent screen is skipped. So prompt **before** expiry. OAUTH
- [C] Requesting a *different* scope set invalidates all earlier tokens. Always request the same full set per app. OAUTH
- [C] LinkedIn may revoke tokens at any time. REFRESH

### Redirect address

- [C] The OAuth guide says to add an HTTPS URL; it must be absolute, no `#`, query parameters ignored, and match the registered value. OAUTH
- [C] LinkedIn's own sample app registers **`http://localhost:8080/login`**, so plain HTTP localhost is accepted. SAMPLE. [3P] Postiz documents `http://localhost:4200/...`. POSTIZDOC
- [U] `http://127.0.0.1` on the standard flow. It is documented only for the native PKCE flow, which a LinkedIn contact must switch on. NATIVE. **Use `localhost`, not `127.0.0.1`.**
- [R] For Tapal on another machine (a CT): a private Tailscale HTTPS name should work, because the redirect happens in the user's browser; or SSH-forward the port and use localhost. Untested.

---

## 2. Post types

One endpoint: `POST https://api.linkedin.com/rest/posts`. Success is **201**, with the ID in the `x-restli-id` header: `urn:li:share:...` or `urn:li:ugcPost:...`. [C POSTS]

Base body, all required except `isReshareDisabledByAuthor` [C POSTS, SCHEMA]:

```json
{
  "author": "urn:li:person:ID | urn:li:organization:ID",
  "commentary": "little text",
  "visibility": "PUBLIC",
  "distribution": {"feedDistribution":"MAIN_FEED","targetEntities":[],"thirdPartyDistributionChannels":[]},
  "lifecycleState": "PUBLISHED",
  "isReshareDisabledByAuthor": false
}
```

`PUBLISHED` is the only state accepted on creation: there is **no native scheduling or draft** through the API. [C SCHEMA]
Live link: `https://www.linkedin.com/feed/update/{urn}/` [C POSTS shows it for ugcPost; U for share URNs]

| Type | `content` | Member | Page | Limits |
|---|---|---|---|---|
| Text | omit | yes | yes | 3,000 characters (section 4) |
| Link | `article` | yes | yes | title under 400 characters, required; description under 4,086 |
| One image | `media` | yes | yes | JPG, PNG, GIF; under 36,152,320 pixels; GIF up to 250 frames |
| Multi-image | `multiImage` | yes | yes | **2 to 20 images**, same formats |
| Video | `media` | yes | yes | MP4, 3 s to 30 min, 75 KB to 500 MB (see conflict) |
| Document | `media` | yes | yes | PDF, PPT, PPTX, DOC, DOCX; 100 MB; 300 pages; `title` required |
| Poll | `poll` | yes | yes | 2 to 4 options |
| Reshare | `reshareContext` | yes in docs | yes | one parent |
| Carousel | | no | no | sponsored only |
| Celebration | | no | no | creation returns 400 [C CELEB] |

[C] "Member yes" means the page lists `w_member_social` as a permission (POSTS, MULTI, POLL, ARTICLE, VIDEOS, DOCS, IMAGES). [U] No official page tests each type with a self-service token.
[C] One `content` type per post. [R] So images, video and a PDF cannot be mixed. ZERNIO agrees [3P].
[U] Image size in MB is not documented. ZERNIO says 8 MB [3P].

### Image, one or many [C IMAGES]

1. `POST /rest/images?action=initializeUpload`
   `{"initializeUploadRequest":{"owner":"{author URN}"}}`
   returns `value.uploadUrl`, `value.image`, `value.uploadUrlExpiresAt`
2. `PUT {uploadUrl}` with the raw bytes and `Authorization: Bearer`; expect 201. [C ASSETS for method and auth; IMAGES links to it]
3. `GET /rest/images/{urn}` until `status` is `AVAILABLE`. Values: `WAITING_UPLOAD`, `PROCESSING`, `AVAILABLE`, `PROCESSING_FAILED`.
4. Post:

```json
"content":{"media":{"id":"urn:li:image:X","altText":"..."}}
"content":{"multiImage":{"images":[{"id":"urn:li:image:A","altText":"..."},{"id":"urn:li:image:B","altText":"..."}]}}
```

The owner must be the same as the post's author. [C MULTI]

**Step 3 does not work for personal profiles.** [C] "Tokens with only `w_member_social` permissions would be unable to perform a GET call for rest/images" on the versioned API. IMAGES. [3P] Postiz skips polling images and documents for personal tokens and waits one cycle. POSTIZ. [R] Do the same: short fixed wait, then post. The legacy docs warn that a post made before a failed image finishes is not visible (ASSETS), so tell the user to check.

### Video [C VIDEOS]

1. `POST /rest/videos?action=initializeUpload`
   `{"initializeUploadRequest":{"owner":"URN","fileSizeBytes":N,"uploadCaptions":false,"uploadThumbnail":false}}`
   returns `value.video`, `uploadInstructions[] {uploadUrl, firstByte, lastByte}`, `uploadToken` (may be empty), and `captionsUploadUrl` / `thumbnailUploadUrl` if asked for.
2. For each instruction, `PUT` bytes firstByte..lastByte inclusive (4 MB parts), `Content-Type: application/octet-stream`. **Save each `ETag`**. Follow the returned ranges; do not compute your own. [C ASSETS] The legacy video upload must not carry the OAuth token. The VIDEOS sample has none either.
3. Optional thumbnail: `PUT thumbnailUploadUrl`, headers `media-type-family: STILLIMAGE`, `Content-Type: application/octet-stream`; 201. No login header in the sample. Formats and sizes are not given; the sample is a `.jpg`, so Tapal sends a JPEG. Adding one later is not documented.
4. Optional captions: section 5.
5. `POST /rest/videos?action=finalizeUpload`
   `{"finalizeUploadRequest":{"video":"URN","uploadToken":"...","uploadedPartIds":["etag1","etag2"]}}`; same order as the parts; 200.
6. `GET /rest/videos/{urn}` until `AVAILABLE`; on `PROCESSING_FAILED` read `processingFailureReason`.
7. Post `"content":{"media":{"id":"urn:li:video:X","title":"..."}}`

- [U] Step 6 with a personal token. VIDEOS lists `w_member_social` and says the caller must match the owner, with no write-only warning. Postiz polls videos on every token [3P POSTIZ].
- [C] Upload URLs typically last 30 days (video). Expired: 401, or 400 `EXPIRED_UPLOAD_URL`.
- **Size conflict inside the same page:** "between 75kb and 500MB" in the specification, "Maximum allowed Videos size is 5GB" in the schema. [R] Use 500 MB.
- **Length:** 30 minutes is stated with a link to ad specifications. [3P] ZERNIO says 10 minutes for personal, 30 for Pages. [R] Warn above 10 minutes on a profile. [U]
- MP4 only per the docs; ZERNIO lists MOV and AVI [3P]. [R] MP4 only.

### Document [C DOCS]

1. `POST /rest/documents?action=initializeUpload` with `owner`; returns `value.uploadUrl`, `value.document`
2. `PUT {uploadUrl}` with bytes and `Authorization: Bearer`; 201
3. `GET /rest/documents/{urn}` until `AVAILABLE` (personal token: [U]; Postiz does not poll [3P])
4. Post `"content":{"media":{"id":"urn:li:document:X","title":"Example.pdf"}}`. `title` is required [C SCHEMA]. Title limit 400 characters [3P AYR].

### Link [C ARTICLE, POSTS]

```json
"content":{"article":{"source":"https://...","title":"...","description":"...","thumbnail":"urn:li:image:X","thumbnailAltText":"..."}}
```

`source` and `title` are required; the rest is optional. **LinkedIn does not scrape the link.** Tapal must fetch title, description and `og:image` itself, upload the image, and send them.
[U] Whether a bare URL in a text-only API post gets an automatic card. The docs only rule out scraping for article posts.

### Poll [C POLL]

```json
"content":{"poll":{"question":"...","options":[{"text":"A"},{"text":"B"}],"settings":{"duration":"THREE_DAYS"}}}
```

Question 140 characters. 2 to 4 options, 30 characters each. Duration `ONE_DAY`, `THREE_DAYS`, `SEVEN_DAYS`, `FOURTEEN_DAYS`. Single vote only. `isVoterVisibleToAuthor:false` returns 400. Cannot be edited. No political, health or other sensitive questions.

### Reshare

[C POSTS] Base body plus `"reshareContext":{"parent":"urn:li:share:X"}`; `root` is read-only.
[3P] A self-service app reported 403 on resharing. MAKE. [R] Leave out of the first LinkedIn release.

---

## 3. Alt text

| Where | Field | Limit | Status |
|---|---|---|---|
| Single image | `content.media.altText` | 4,086 characters, under 120 recommended | [C IMAGES] example and limit |
| Each image of many | `content.multiImage.images[].altText` | 4,086, under 120 recommended | [C MULTI] example and limit |
| Link thumbnail | `content.article.thumbnailAltText` | under 4,086 | [C ARTICLE] |
| Video | `content.media.altText` | none given | **[U]** the shared Media object lists `altText` as "alternate text for the media" and its `id` covers "image or video" (SCHEMA); no video example uses it (VIDEOS). AYR says LinkedIn does not support it [3P] |
| Document | `content.media.altText` | none given | **[U]** same generic field; not on DOCS. AYR says not supported [3P] |
| Comment image | none | | [C COMMENTS] only `entity` is documented |

- [C] Alt text belongs to the **post request, not the upload**: `initializeUpload` has no such field (IMAGES).
- [C] It is not among the fields that can be updated later (POSTS), so it must be right before publishing.
- [U] How the 4,086 is counted.
- [R] Offer alt text for images and link thumbnails. For video use captions; for documents use `title`. Do not show an alt box there until a real test succeeds. Tapal's `media.alt text` column is enough, but a link post also needs its own thumbnail alt text.

---

## 4. Commentary: "little text"

### Escaping [C LITTLE]

Reserved, 15 characters, each needing a backslash in plain text, even when not part of a mention or hashtag:

```
\  |  {  }  @  [  ]  (  )  <  >  #  *  _  ~
```

The JSON encoder then doubles the backslash. `strings.NewReplacer` makes a single pass, so it is safe; chained replaces must do `\` first.

- [3P] An unescaped `(` can cut the rest of the post off **silently, with a success response**. Reported by OTTEXT and a Microsoft Q&A thread (https://learn.microsoft.com/en-us/answers/questions/5741122/issues-when-mentioning-urns-with-special-character, seen in search results only). This is the most dangerous bug to have here; test it.
- [3P] OTTEXT also lists the backtick; the official grammar does not. Follow the official list.
- URLs containing `_`, `#`, `(`: the rule is to escape them too. [U] whether the link still opens correctly. Test.

### Hashtags

- [C] `#coding` works in commentary; the canonical template is `{hashtag|\#|coding}`. POSTS, LITTLE. So escaping every `#` turns hashtags into plain text [3P OTTEXT].
- [R] Convert each `#word` the user typed to `{hashtag|\#|word}` and escape everything else.
- [C] The grammar allows any escaped text inside the template, so `_` is sent as `\_` (read again 2026-12-23). [U] How LinkedIn shows it.

### Mentions

- [C] `@[Name](urn:li:organization:ID)` or `urn:li:person:ID`. Case-sensitive. An organisation's full name must match exactly; for a person one of the names is enough. On a mismatch the text appears plain. POSTS
- [C] Finding people needs the restricted `r_organization_followers`, and returns only followers of the Page. TYPEAHEAD
- [C] Organisation lookup by name in the URL: `GET /rest/organizations?q=vanityName&vanityName=x`, needs `rw_organization_admin`. ORG
- [3P] Self-service apps have no lookup at all. OTMENTION. [R] Allow a pasted organisation ID at most, or leave mentions out.

### The 3,000 limit

- [C] 3,000 characters per post: LinkedIn help (HELPPOST) and the legacy API (UGC).
- [U] The Posts API gives no number; it only lists 400 `FIELD_LENGTH_TOO_LONG` (POSTS). One forum user claims 4,000.
- [U] Counting method. OTTEXT says UTF-16 units, so many emoji count as 2, and that escape backslashes do not count [3P].
- [R] Count UTF-16 units of the *unescaped* text; refuse above 3,000. In Go: `len(utf16.Encode([]rune(s)))`. The browser's `s.length` gives the same number.
- [3P] Empty commentary may return 422; one author sends a single space for image-only posts. DEVTO

---

## 5. Other options

| Option | Field | Notes |
|---|---|---|
| Visibility | `visibility` | `PUBLIC`, `CONNECTIONS`, `LOGGED_IN`, `CONTAINER` [C SCHEMA]. The self-service guide lists only `PUBLIC` and `CONNECTIONS` [C SHARE]. `CONNECTIONS` for personal accounts only [3P AYR] |
| Feed | `distribution.feedDistribution` | `MAIN_FEED`; `NONE` makes a Page "dark post" for ads [C POSTS] |
| Page audience | `distribution.targetEntities` | needs over 300 matching followers [C POSTS]. [R] skip |
| No reshares | `isReshareDisabledByAuthor` | boolean [C SCHEMA] |
| Turn off comments | `POST /rest/socialMetadata/{urn}?actor={urn}` body `{"patch":{"$set":{"commentsState":"CLOSED"}}}`; 202 | second call after posting; needs the `_social_feed` scopes; closing deletes existing comments [C SOCMETA] |
| Edit text | `POST /rest/posts/{urn}`, header `X-RestLi-Method: PARTIAL_UPDATE`, `{"patch":{"$set":{"commentary":"..."}}}`; 204 | [C POSTS] |
| Delete | `DELETE /rest/posts/{urn}`; 204, idempotent | [C POSTS] |
| Button | `contentCallToActionLabel`, `contentLandingPage` | mainly for ads [C SCHEMA]. [R] skip |
| Groups | `container` | field exists [C SCHEMA]; AYR says group posting is unsupported [3P] |

### First comment

`POST /rest/socialActions/{encoded post URN}/comments` [C COMMENTS]

```json
{"actor":"{author URN}","object":"{post URN}","message":{"text":"..."}}
```

- [C] ID comes back in `x-restli-id`. Mentions use `message.attributes` with `start` and `length`, **not little text**, so do not escape comments.
- [C] An image goes in `content:[{"entity":{"image":"urn:li:image:X"}}]`, but the same page also lists a 403 saying images in comments are not supported.
- [C] The comments page requires **`w_member_social_feed`** (profile) or **`w_organization_social_feed`** (Page). Both come only with the Community Management product. INCR
- **Conflict, so [U] for personal profiles:** the open-permissions page says `w_member_social` covers "post, comment and like" (ACCESS). MAKE reports 403 on reactions with exactly those self-service scopes [3P]; no first-hand report on comments was found. **Test in phase 0 before promising it.**
- [U] Comment length: not documented.
- [C] Separate one-minute limit: 429 "Comment create throttled". COMMENTS
- [R] Give the comment its own status. A failed comment must never cause the post to be sent again.
- [U] Whether a video post still processing accepts a comment.

### Video captions [C VIDEOS]

- `uploadCaptions:true` at step 1, then `POST captionsUploadUrl` as multipart: part `metadata` = `{"format":"SRT","formattedForEasyReader":true,"largeText":true,"source":"USER_PROVIDED","locale":{"variant":"AMERICAN","country":"US","language":"EN"},"transcriptType":"CLOSED_CAPTION"}`, part `file` = the SRT as `text/plain`; 201.
- One file per video, **English only**. A feed video still shows if captions fail.
- [U] Whether this upload needs an auth header; the sample has none.

### Labels

- [C] No field for AI-made content, paid partnership or similar in the post schema. SCHEMA
- [C, via search extract] LinkedIn shows a "Cr" mark automatically when an image or video carries C2PA data. HELPC2PA. [R] Tapal's JPEG conversion would remove that data; send originals unchanged when they already fit.

---

## 6. Limits, errors, and "did it post?"

### Rate limits

- [C] Per app and per member, per 24 h, reset at midnight UTC. Over the limit: 429. Numbers are shown only in the developer portal's Analytics tab. RATE
- [C] Share on LinkedIn: 150 requests per member and 100,000 per app per day. SHARE (documents the legacy API)
- [C] Community Management Development tier: 100 per member, 500 per app, no BATCH_GET. INCR
- [R] Every poll counts as a call. One 20-image post is 20 init calls plus 1 post, before polling (upload PUTs go to another host; [U] whether they count). Poll slowly: 5 s, 10 s, 20 s, then 30 s, and give up after about 10 minutes.
- [C] Legacy docs also mention a daily share limit per author: 429 "UGC action was blocked because a share limit has been reached". UGC
- [U] `Retry-After` header: not documented.

### What to do per result of `POST /rest/posts`

The code meanings are [C] POSTS, ERRGEN, ERRMKT, UGC. The Tapal column is [R].

| Result | Meaning | Tapal |
|---|---|---|
| 201 | Accepted | `published`; save `x-restli-id` |
| Failed before sending (DNS, refused, TLS) | Nothing sent | retry |
| 400 (`MISSING_FIELD`, `INVALID_*`, `FIELD_LENGTH_TOO_LONG`, `VERSION_MISSING`) | Not posted | `failed`, no automatic retry |
| 400 `MEDIA_ASSET_WAITING_UPLOAD`, `MEDIA_ASSET_PROCESSING_FAILED` | Not posted | upload again |
| 401 (empty, invalid, expired, revoked) | Not posted | `failed`, "Reconnect" |
| 403 `ACCESS_DENIED` | Not posted; missing scope or Page role | `failed`; say which; reconnecting helps only if the scope is missing |
| 409 `CONFLICT` | Write conflict; docs say retry | retry once, then `unknown` |
| 422 "Content is a duplicate of {URN}" | Not posted again; the match already exists | see below |
| 422 other | Not posted | `failed`, show message |
| 426 `NONEXISTENT_VERSION` | Not posted; version retired | `failed`, "Update Tapal" |
| 429 | Not posted | retry later; a daily limit clears at midnight UTC, so three quick tries are pointless |
| 500, 502, 503, 504, timeout, connection lost after sending | **May have posted** | `unknown`, never resend |

LinkedIn's docs say to retry 500 and 503. They do not promise that nothing was created, so do not follow that for the final step. It is safe for uploads. ERRGEN also says token-check failures can appear as 500.

No idempotency key is documented. [U as an absence; POSTIZ also states there is none, 3P]

### Checking after a timeout

**Page: possible.** [C POSTS] Needs `r_organization_social`:

`GET /rest/posts?q=author&author={encoded URN}&count=10&sortBy=CREATED&viewContext=AUTHOR`, header `X-RestLi-Method: FINDER`

[R] Match `createdAt` within the attempt window and the same commentary after normalising hashtags (they come back as `{hashtag|\#|x}`) and escapes. Found: `published`. Not found: stay `unknown`, since listing delay is undocumented.

**Personal profile: not possible.** [C] Reading a member's posts needs `r_member_social`, which is restricted (POSTS), and LinkedIn says it is **closed and not accepting requests** (CMOVER FAQ 6). So: `unknown`, a button to open the profile's activity page, then "It is there" or "Send again".

**The duplicate reply as evidence.** [C, legacy API] Exact duplicates of a recent post are refused with 422 naming the original's URN, and the block ends after 10 minutes. UGC. [3P] ZERNIO says refusals occur weeks later; Sendible (search extract) says usually 10 minutes. [U] on `/rest/posts`.
[R] If the user chooses "Send again" and gets this 422, mark the target `published` and save the URN. **Never resend automatically to probe:** if the first try did not post, the probe does.
It also means recurring posts with identical text can be refused; warn.

### A 201 is not always the end

[C SCHEMA] A post can be `PUBLISH_REQUESTED` (still processing) and later `PUBLISH_FAILED`. For Pages, `GET /rest/posts/{urn}?viewContext=AUTHOR` shows it. Personal tokens cannot check; waiting for the video to be `AVAILABLE` first reduces the risk. Do not create a second post after `PUBLISH_FAILED` [3P BUNDLE].

### Page connection

- [C ACL] `GET /rest/organizationAcls?q=roleAssignee&state=APPROVED`; elements carry `role` and `organization` (some samples say `organizationTarget`; accept both). `count=100` is Tapal's choice: the page gives no maximum. Then `GET /rest/organizations/{id}` for `localizedName` (ORG; ADMINISTRATOR only).
- [C] Posting roles: ADMINISTRATOR, DIRECT_SPONSORED_CONTENT_POSTER, CONTENT_ADMIN (POSTS). The ACL page spells the last `CONTENT_ADMINISTRATOR`; accept both.
- [C] Images, videos and documents owned by a Page need ADMIN or DSC permission (IMAGES, VIDEOS, DOCS), so a content admin may be able to post text but not media. AYR reports this for video [3P].

### Storage rules

[C STORAGE] For the Marketing APIs: post IDs, own person ID and own profile may be kept without limit. Members' social activity *retrieved from LinkedIn* 48 hours. Data the user typed into Tapal is not covered. Do not store read-back content.

---

## 7. PLAN.md: corrections and gaps

### Wrong or out of date

1. **Section 2, "LinkedIn Page: needs LinkedIn's approval"** understates it: only registered legal organisations, for commercial use, with two review stages. Every self-hoster would need their own approval. Most individuals should expect no Page posting.
2. **Sections 8 and 11, "probably a separate app"**: it is required (new app, no other products).
3. **Section 5, automatic check after a crash**: personal posts can never be looked up. Pages can.
4. **Section 5, "Three tries at most"**: useless against a daily 429 unless the retry waits until midnight UTC.
5. **Section 9, "Platform logins need an HTTPS address"**: not for LinkedIn on the same machine; `http://localhost:8080/...` is used in LinkedIn's own sample. `TAPAL_ADDR=127.0.0.1:8080` is fine for listening, but the redirect URL should say `localhost`.
6. **Section 2 media list** omits multi-image (2 to 20), polls, link posts with a card, GIF, and PPT/DOC files.
7. **Section 2, "Reconnect every 60 days"** is right for profiles. A Page app may get refresh tokens; then once a year.
8. **Section 12, version risk** is right (202601 ends 2027-01-15). Start on `202611`, good until 2027-11-16. An installed Tapal older than a year **stops posting** with 426, so the setup checker must warn. Consider a `.env` override.
9. **Section 6, "Images are converted to JPEG"**: not needed for LinkedIn (JPG, PNG, GIF accepted). Converting would break animated GIFs and remove C2PA data.

### Missing

1. Little-text escaping: without it posts can be cut off silently.
2. Link cards: Tapal must fetch the page and upload the thumbnail. The fetcher must block private addresses (SSRF).
3. Alt text per image and for the link thumbnail, plus a warning when missing.
4. Document title (required). Video title, thumbnail, SRT captions (English).
5. Visibility (Public or Connections) and "no reshares".
6. First comment on profiles is unproven; section 3's wording "where the API allows it" is right, but it needs its own scope and status.
7. Per-target options are not in the data model: `targets` needs a place for visibility, reshare flag, link card, poll, document title, first comment and its status.
8. Resumable uploads: save media URNs so a retry does not upload again.
9. Prompt to reconnect *before* expiry (consent is then skipped), for example at 7 days. A scheduled post dated after expiry should warn when it is scheduled.
10. Duplicate text refusals affect recurring posts.
11. The composer count must use UTF-16 units.

### Phase 0 tests to settle the open points

With a self-service app and a throwaway post each time:

1. `/rest/posts` at 202611: text, one image, 2 images, video, PDF, link, poll.
2. `GET /rest/videos/{urn}` and `/rest/documents/{urn}` with the personal token.
3. First comment with only `w_member_social`.
4. `altText` on a video and on a PDF: accepted, ignored or refused.
5. Redirects: `http://localhost:8080`, `http://127.0.0.1:8080`, a Tailscale HTTPS name.
6. Text with every reserved character, a URL containing `_` and `(`, and a hashtag.
7. 3,000 plain characters; 2,999 plus an emoji; 3,000 including characters that need escaping.
8. The same text twice: record the exact 422 body and when it clears.
9. A bare URL in text only: is a card shown?
10. A video over 500 MB and one over 10 minutes.

## Not checked

- The Marketing API Terms and general API Terms were not read in full.
- CHANGES was read for January to November 2026 only through a page summary.
- Search extracts, not full pages: HELPC2PA, the Microsoft Q&A thread, Sendible.
- Page likes, reactions, events and ads were out of scope.
