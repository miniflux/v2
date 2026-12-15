# Miniflux REST API

This document describes the REST API implemented by the `internal/api` package in this repository.

The REST API is the native Miniflux API. It covers everything the web interface can do with feeds, categories, entries and users. The Fever and Google Reader compatible APIs are documented separately in [`internal/fever/README.md`](../fever/README.md) and [`internal/googlereader/README.md`](../googlereader/README.md).

## Endpoint

- API prefix: `BASE_URL/v1/`
- `BASE_URL` includes the Miniflux root URL and any configured base path
- Request bodies: JSON, except `POST /v1/import`, which takes an OPML document
- Response bodies: JSON, except `GET /v1/export`, which returns an OPML document
- The API is enabled by default. Set `DISABLE_API=1` to turn it off, which removes every `/v1/` route.

## Authentication

Every endpoint requires authentication. Two methods are supported:

- API key, sent in the `X-Auth-Token` header. This is the preferred method.
- HTTP Basic authentication with the Miniflux username and password.

Users create API keys from **Settings > API Keys** in the web interface, or with `POST /v1/api-keys`.

```bash
curl -H "X-Auth-Token: your-api-key" https://miniflux.example.org/v1/me
curl -u your-username https://miniflux.example.org/v1/me
```

Rules:

- `X-Auth-Token` is checked first. When the header is present and the key is unknown, the request fails with `401`, even if valid Basic credentials are also sent.
- Basic authentication is used only when `X-Auth-Token` is absent or empty.
- Basic authentication is refused when local authentication is disabled with `DISABLE_LOCAL_AUTH`. API keys keep working.
- Basic authentication is refused with `403` on requests other than `GET` and `HEAD` that carry an `Origin` header, which browsers add to every `POST`, `PUT` and `DELETE`. Browser-based clients must use an API key.
- Each successful request updates the user's last login time. With an API key, it also updates the key's `last_used_at`.

On failure, the server returns `401` with:

```json
{
  "error_message": "access unauthorized"
}
```

The `WWW-Authenticate: Basic realm="Restricted"` header is sent with the `401` unless an API key was rejected.

### Administrator endpoints

Some user management endpoints require an administrator account. Other users receive `403`:

```json
{
  "error_message": "access forbidden"
}
```

Every other endpoint only acts on the authenticated user's own data. A resource owned by another user is treated as if it did not exist.

### CORS

Every response, including errors, carries these headers:

```text
Access-Control-Allow-Origin: *
Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS
Access-Control-Allow-Headers: X-Auth-Token, Authorization, Content-Type, Accept
```

An `OPTIONS` request to any `/v1/` path returns `204` with `Access-Control-Max-Age: 3600`. It does not need authentication.

## Common conventions

### Status codes

- `200`: success with a response body
- `201`: resource created, or updated by some `PUT` endpoints (see each endpoint)
- `202`: request accepted, work continues in the background, no response body
- `204`: success without a response body
- `400`: invalid request: malformed JSON, failed validation, or an invalid ID in the path
- `401`: missing or invalid credentials
- `403`: the endpoint requires an administrator
- `404`: the resource does not exist or belongs to another user
- `415`: a JSON body sent without `Content-Type: application/json`
- `500`: server-side failure, including errors while fetching a remote feed or web page

### Error body

Errors handled by the API return a JSON body:

```json
{
  "error_message": "This feed already exists."
}
```

Validation messages are in English. A `500` response carries the underlying error message, for example `fetcher: resource not found (404 status code)` when a remote feed cannot be fetched.

Two errors come from the Go router instead and are plain text:

- an unknown path under `/v1/` returns `404` with the body `404 page not found`
- a known path with an unsupported method returns `405` with the body `Method Not Allowed`

### Requests

- Requests with a JSON body must send `Content-Type: application/json`. Other types, or no type, get `415`. `POST /v1/import` takes the OPML document with any content type.
- JSON bodies are decoded leniently: unknown fields are ignored.
- Request bodies are limited by `HTTP_SERVER_MAX_BODY_SIZE` (15 MiB by default).
- IDs in paths must be positive integers. Other values return `400`, for example `invalid feed ID`. The only exception is `GET /v1/users/{username}`.
- Update endpoints apply partial updates: a field left out of the request keeps its current value.

### Responses

- IDs are 64-bit integers.
- Timestamps are RFC 3339 strings. Their UTC offset is not consistent from one field to the next, so compare them as instants, not as strings.
- Lists are returned as JSON arrays, also when they are empty.
- Responses are compressed with brotli, gzip or deflate when the client sends a matching `Accept-Encoding` header.

## Objects

### User

```json
{
  "id": 1,
  "username": "admin",
  "is_admin": true,
  "theme": "light_serif",
  "language": "en_US",
  "timezone": "UTC",
  "entry_sorting_direction": "asc",
  "entry_sorting_order": "published_at",
  "entries_per_page": 100,
  "categories_sorting_order": "unread_count",
  "default_home_page": "unread",
  "display_mode": "standalone",
  "gesture_nav": "tap",
  "default_reading_speed": 265,
  "cjk_reading_speed": 500,
  "media_playback_rate": 1,
  "stylesheet": "",
  "custom_js": "",
  "external_font_hosts": "",
  "block_filter_entry_rules": "",
  "keep_filter_entry_rules": "",
  "mark_read_on_view": true,
  "mark_read_on_media_player_completion": false,
  "always_open_external_links": false,
  "open_external_links_in_new_tab": true,
  "keyboard_shortcuts": true,
  "show_reading_time": true,
  "entry_swipe": true,
  "google_id": "",
  "openid_connect_id": "",
  "last_login_at": "2026-12-04T05:16:13.382252Z"
}
```

Notes:

- the password is never returned
- `last_login_at` is `null` until the user logs in or uses the API

### Category

```json
{
  "id": 2,
  "title": "News",
  "user_id": 1,
  "hide_globally": false
}
```

Notes:

- `hide_globally` hides the category's entries from the global unread list
- `feed_count` and `total_unread` are added only by `GET /v1/categories?counts=true`

### Feed

```json
{
  "id": 1,
  "user_id": 1,
  "feed_url": "https://example.org/feed.xml",
  "site_url": "https://example.org/",
  "title": "Example Feed",
  "description": "An example feed",
  "language": "en",
  "checked_at": "2026-12-04T05:15:48.737301Z",
  "next_check_at": "2026-12-04T06:15:48.737301Z",
  "etag_header": "",
  "last_modified_header": "Fri, 04 Dec 2026 05:15:27 GMT",
  "parsing_error_message": "",
  "parsing_error_count": 0,
  "scraper_rules": "",
  "rewrite_rules": "",
  "urlrewrite_rules": "",
  "blocklist_rules": "",
  "keeplist_rules": "",
  "block_filter_entry_rules": "",
  "keep_filter_entry_rules": "",
  "user_agent": "",
  "accept_language": "",
  "cookie": "",
  "username": "",
  "password": "",
  "proxy_url": "",
  "disabled": false,
  "no_media_player": false,
  "ignore_http_cache": false,
  "allow_self_signed_certificates": false,
  "fetch_via_proxy": false,
  "hide_globally": false,
  "disable_http2": false,
  "crawler": false,
  "ignore_entry_updates": false,
  "pushover_enabled": false,
  "pushover_priority": 0,
  "ntfy_enabled": false,
  "ntfy_priority": 3,
  "ntfy_topic": "",
  "gotify_enabled": false,
  "gotify_token": "",
  "apprise_service_urls": "",
  "webhook_url": "",
  "category": {
    "id": 2,
    "title": "News",
    "user_id": 1,
    "hide_globally": false
  },
  "icon": {
    "feed_id": 1,
    "icon_id": 7,
    "external_icon_id": "c0ffee..."
  }
}
```

Notes:

- `username`, `password` and `cookie` are the credentials Miniflux sends when fetching the feed. They are returned as stored.
- `parsing_error_count` and `parsing_error_message` describe the last failed refreshes
- `icon.icon_id` is `0` when the feed has no icon
- the Pushover, ntfy, Gotify, Apprise and webhook fields are per-feed notification settings. They are read-only in this API.

### Entry

```json
{
  "id": 2,
  "user_id": 1,
  "feed_id": 1,
  "status": "unread",
  "hash": "4283f5492cab7513783881e8a51e380dc6cbc574c5ad3a90926e3c314e35dedd",
  "title": "Second post",
  "url": "https://example.org/second",
  "comments_url": "",
  "language": "en",
  "published_at": "2026-12-01T10:00:00Z",
  "created_at": "2026-12-04T05:15:48.769785Z",
  "changed_at": "2026-12-04T05:15:48.769785Z",
  "content": "<p>Second post content.</p>",
  "author": "Alice",
  "share_code": "",
  "starred": false,
  "reading_time": 1,
  "tags": ["news"],
  "enclosures": [
    {
      "id": 1,
      "user_id": 1,
      "entry_id": 2,
      "url": "https://example.org/episode.mp3",
      "mime_type": "audio/mpeg",
      "size": 12345,
      "media_progression": 0
    }
  ],
  "feed": {
    "id": 1,
    "title": "Example Feed",
    "feed_url": "https://example.org/feed.xml",
    "site_url": "https://example.org/",
    "category": {
      "id": 2,
      "title": "News",
      "user_id": 1,
      "hide_globally": false
    },
    "icon": {
      "feed_id": 1,
      "icon_id": 7,
      "external_icon_id": "c0ffee..."
    }
  }
}
```

Notes:

- `status` is `read` or `unread`
- `published_at` is converted to the user's timezone
- `changed_at` is updated when the status, the starred flag or the share code changes. Editing the title or the content does not change it.
- `reading_time` is the estimated reading time in minutes
- `share_code` is empty unless the entry is shared. A shared entry is public at `BASE_URL/share/<share_code>`.
- `content` and enclosure URLs may be rewritten to go through the Miniflux media proxy, depending on `MEDIA_PROXY_MODE`
- `hash` is the deduplication key of the entry within its feed
- The `feed` object has every feed field, but only some are filled. The example above lists the main ones. The others are empty or zero, so call `GET /v1/feeds/{feedID}` for the full feed.

### Enclosure

```json
{
  "id": 1,
  "user_id": 1,
  "entry_id": 2,
  "url": "https://example.org/episode.mp3",
  "mime_type": "audio/mpeg",
  "size": 12345,
  "media_progression": 0
}
```

`media_progression` is the playback position in seconds.

### Icon

```json
{
  "id": 7,
  "mime_type": "image/png",
  "data": "image/png;base64,iVBORw0KGgo..."
}
```

`data` is the MIME type followed by `;base64,` and the encoded image. Unlike a data URL, it has no `data:` prefix.

### API key

```json
{
  "id": 1,
  "user_id": 1,
  "description": "My client",
  "token": "1bfcad2d97e8542a1c88b211eee0228b833a2222ca49ded3115b5200cda19c00",
  "last_used_at": null,
  "created_at": "2026-12-03T21:15:48.03941-08:00"
}
```

`token` is returned only when the key is created. Miniflux stores a SHA-256 digest of it, so a lost token cannot be recovered.

## Entry filters

The four entry listing endpoints read the same query parameters:

- `GET /v1/entries`
- `GET /v1/feeds/{feedID}/entries`
- `GET /v1/categories/{categoryID}/entries`
- `GET /v1/entries/ids`

Filters:

- `status`: `read` or `unread`. Repeat it to match several statuses, for example `status=read&status=unread`.
- `starred`: `true` or `false`
- `feed_id`: only entries of this feed
- `category_id`: only entries of feeds in this category
- `tags`: only entries that have this tag, case-insensitive. Repeat it to require several tags.
- `search`: full-text search, using PostgreSQL `websearch_to_tsquery` syntax
- `globally_visible`: `true` to exclude entries from feeds and categories hidden from the global unread list
- `before_entry_id`, `after_entry_id`: only entries with a smaller or larger ID
- `before`, `after`: only entries published before or after this Unix timestamp in seconds
- `published_before`, `published_after`: same as `before` and `after`
- `changed_before`, `changed_after`: only entries whose `changed_at` is before or after this Unix timestamp in seconds

Sorting and pagination:

- `order`: one of `id`, `status`, `changed_at`, `published_at`, `created_at`, `category_title`, `category_id`, `title`, `author`
- `direction`: `asc` or `desc`
- `limit`: maximum number of results
- `offset`: number of results to skip

Rules shared by all four endpoints:

- an unknown `status`, `order` or `direction` returns `400`
- a `search` or `tags` value that is not valid UTF-8, or contains a null byte, returns `400`
- a timestamp beyond the PostgreSQL range returns `400`
- a `feed_id` or `category_id` that does not belong to the user returns `400` with `invalid feed ID` or `invalid category ID`, not `404`
- with `search`, results are sorted by `order` first, then by search rank
- `id` is always added as the last sort key, so pagination is stable
- conditions are combined with AND

### Differences between `GET /v1/entries` and `GET /v1/entries/ids`

`GET /v1/entries` and the feed and category variants are lenient:

- default sort: `published_at`, `asc`
- default `limit` is `100`, maximum `1000`. A larger value returns `400`. A value of `0` returns up to `1000` entries.
- a non-numeric or negative `limit`, `offset`, `feed_id`, `category_id`, `before_entry_id`, `after_entry_id` or timestamp is ignored, and its default applies
- a `starred` or `globally_visible` value that is not a boolean is ignored

`GET /v1/entries/ids` validates strictly:

- default sort: `id`, `desc`
- default and maximum `limit` is `10000`. A larger, zero, negative or non-numeric value is replaced by `10000`, and an invalid `offset` is replaced by `0`.
- `feed_id`, `category_id`, `before_entry_id` and `after_entry_id` must be positive integers
- timestamps must be non-negative integers
- `starred` and `globally_visible` must be exactly `true` or `false`
- every filter and sort parameter except `status` and `tags` may appear only once
- an empty `status` value returns `400`

The feed and category endpoints also reject an invalid scope parameter that the path does not set: `category_id` on the feed endpoint, and `feed_id` on the category endpoint. The ID in the path takes precedence over the same parameter in the query string.

## Endpoint reference

### Users

#### `GET /v1/me`

Returns the authenticated user as a user object.

#### `GET /v1/users`

Administrator only. Returns every user as an array of user objects.

#### `GET /v1/users/{userID}` and `GET /v1/users/{username}`

Administrator only. Returns one user.

- a positive integer is looked up as a user ID, anything else as a username
- a username made only of digits cannot be looked up by name
- returns `404` when the user does not exist

#### `POST /v1/users`

Administrator only. Creates a user and returns it with `201`.

Request body:

```json
{
  "username": "bob",
  "password": "secret123",
  "is_admin": false
}
```

Fields:

- `username`: required. Letters, digits and the characters `_`, `-`, `@` and `.` only. Must be unique.
- `password`: required, at least 6 characters
- `is_admin`: optional boolean
- `google_id`, `openid_connect_id`: optional, link the account to an external login

Errors:

- `400` `This user already exists.`
- `400` `The password must have at least 6 characters.`

#### `PUT /v1/users/{userID}`

Updates a user. Returns `201` with the updated user object.

Access:

- administrators can update any user
- other users can update only themselves, and get `403` for anyone else
- other users cannot grant themselves administrator rights: `is_admin: true` returns `400`

Request body, every field optional:

```json
{
  "theme": "dark_serif",
  "entries_per_page": 50
}
```

Fields and accepted values:

- `username`: same rules as for creation
- `password`: at least 6 characters. Refused when `DISABLE_LOCAL_AUTH` is set. Changing it signs the user out of every web session.
- `is_admin`: boolean
- `theme`: `light_serif`, `light_sans_serif`, `dark_serif`, `dark_sans_serif`, `system_serif`, `system_sans_serif`
- `language`: a locale code supported by Miniflux, such as `en_US` or `fr_FR`
- `timezone`: an IANA timezone name, such as `Europe/Paris`
- `entry_sorting_direction`: `asc` or `desc`
- `entry_sorting_order`: `published_at` or `created_at`
- `entries_per_page`: from `1` to `1000`
- `categories_sorting_order`: `alphabetical` or `unread_count`
- `default_home_page`: `unread`, `starred`, `history`, `feeds`, `categories`
- `display_mode`: `fullscreen`, `standalone`, `minimal-ui`, `browser`
- `gesture_nav`: `none`, `tap`, `swipe`
- `default_reading_speed`, `cjk_reading_speed`: positive integers, in words per minute
- `media_playback_rate`: from `0.25` to `4`
- `external_font_hosts`: a list of domain names separated by spaces
- `block_filter_entry_rules`, `keep_filter_entry_rules`: entry filter rules, validated when not empty
- `stylesheet`, `custom_js`: strings
- `mark_read_on_view`, `mark_read_on_media_player_completion`, `always_open_external_links`, `open_external_links_in_new_tab`, `keyboard_shortcuts`, `show_reading_time`, `entry_swipe`: booleans

An invalid value returns `400` with a message such as `Invalid theme.`

#### `DELETE /v1/users/{userID}`

Administrator only. Deletes the user with all their data. Returns `204`.

- administrators cannot delete themselves: `400` `you cannot remove yourself`
- returns `404` when the user does not exist

#### `PUT /v1/users/{userID}/mark-all-as-read`

Marks all unread entries of the user as read. Returns `204`.

- `{userID}` must be the authenticated user. Any other ID returns `403`, also for administrators.

### API keys

#### `GET /v1/api-keys`

Returns the user's API keys. The `token` field is omitted.

#### `POST /v1/api-keys`

Creates an API key. Returns `201` with the API key object, including `token`.

Request body:

```json
{
  "description": "My client"
}
```

Errors:

- `400` `All fields are mandatory.` when `description` is empty
- `400` `This API Key already exists.` when the user already has a key with this description

#### `DELETE /v1/api-keys/{apiKeyID}`

Deletes an API key. Returns `204`, or `404` when the key does not exist.

### Categories

#### `GET /v1/categories`

Returns the user's categories, sorted by title.

Optional query parameters:

- `counts=true`: adds `feed_count` and `total_unread` to each category, and sorts the list by the user's `categories_sorting_order` setting

Example with `counts=true`:

```json
[
  {
    "id": 2,
    "title": "News",
    "user_id": 1,
    "hide_globally": false,
    "feed_count": 1,
    "total_unread": 2
  }
]
```

#### `POST /v1/categories`

Creates a category. Returns `201` with the category object.

Request body:

```json
{
  "title": "News",
  "hide_globally": false
}
```

Errors:

- `400` `The title is mandatory.`
- `400` `This category already exists.`

#### `PUT /v1/categories/{categoryID}`

Updates a category. Returns `201` with the category object.

Request body, every field optional:

```json
{
  "title": "World News",
  "hide_globally": true
}
```

The title cannot be empty, and must not be used by another category of the user.

#### `DELETE /v1/categories/{categoryID}`

Deletes a category. Returns `204`.

Deleting a category also deletes its feeds and their entries. The API does not prevent deleting the last category, but a user without categories cannot add feeds.

#### `PUT /v1/categories/{categoryID}/mark-all-as-read`

Marks as read the unread entries of the category that were published before the request. Returns `204`.

#### `PUT /v1/categories/{categoryID}/refresh`

Queues a background refresh of the category's feeds. Returns `204` immediately.

Only feeds that are due for a check are refreshed. Disabled feeds, and feeds that reached the parsing error limit (`POLLING_PARSING_ERROR_LIMIT`), are skipped.

#### `GET /v1/categories/{categoryID}/feeds`

Returns the feeds of a category as an array of feed objects. Returns `404` when the category does not exist.

#### `GET /v1/categories/{categoryID}/entries`

Returns the entries of a category. See [Entry filters](#entry-filters) for the query parameters and `GET /v1/entries` for the response.

#### `GET /v1/categories/{categoryID}/entries/{entryID}`

Returns one entry of the category as an entry object. Returns `404` when the entry does not exist or is not in this category.

### Feeds

#### `GET /v1/feeds`

Returns the user's feeds as an array of feed objects. Feeds with parsing errors come first, then the list is sorted by title.

#### `GET /v1/feeds/counters`

Returns the number of read and unread entries per feed. The keys are feed IDs.

```json
{
  "reads": {
    "1": 12
  },
  "unreads": {
    "1": 2,
    "4": 7
  }
}
```

A feed without read or unread entries is missing from the matching map.

#### `GET /v1/feeds/{feedID}`

Returns one feed object, or `404`.

#### `POST /v1/feeds`

Subscribes to a feed. Miniflux downloads and parses the feed before answering, then returns `201`:

```json
{
  "feed_id": 1
}
```

Request body:

```json
{
  "feed_url": "https://example.org/feed.xml",
  "category_id": 2
}
```

Fields:

- `feed_url`: required, an absolute `http` or `https` URL. Must not already be one of the user's feeds.
- `category_id`: optional. Defaults to the user's first category.
- `crawler`: fetch the original web page of each entry
- `user_agent`, `cookie`: sent when fetching the feed
- `accept_language`: optional HTTP `Accept-Language` value, for example `it-IT,it;q=0.9,en;q=0.8`. Defaults to empty (no header). Only printable ASCII is accepted. Discovery and feed requests send it only to the site of the respective request URL. Article downloads can also send it to the site of `site_url`. Each request, including redirects, must match an allowed host or share its registrable domain.
- `username`, `password`: HTTP Basic credentials for the feed
- `proxy_url`: proxy for this feed, with an `http`, `https`, `socks5` or `socks5h` scheme
- `fetch_via_proxy`: use the proxy configured with `HTTP_CLIENT_PROXY`
- `allow_self_signed_certificates`, `disable_http2`, `ignore_http_cache`: fetcher options
- `disabled`, `no_media_player`, `hide_globally`, `ignore_entry_updates`: booleans
- `scraper_rules`, `rewrite_rules`, `urlrewrite_rules`: content processing rules
- `blocklist_rules`, `keeplist_rules`: regular expressions
- `block_filter_entry_rules`, `keep_filter_entry_rules`: entry filter rules

Errors:

- `400` `The URL and the category are mandatory.`
- `400` `Invalid feed URL.`
- `400` `This feed already exists.`
- `400` `This category does not exist or does not belong to this user.`, also when `category_id` is left out and the user has no category
- `400` when a rule, `proxy_url`, or `accept_language` is invalid
- `500` when the feed cannot be fetched or parsed, with the fetcher or parser message

#### `PUT /v1/feeds/{feedID}`

Updates a feed. Returns `201` with the updated feed object.

The request accepts the same fields as `POST /v1/feeds`, plus `site_url`, `title` and `description`. Every field is optional.

```json
{
  "title": "Example Feed (renamed)",
  "category_id": 3,
  "crawler": true
}
```

Rules:

- `feed_url`, `site_url` and `title` cannot be set to an empty string. URLs must be absolute.
- an empty `description` is ignored and keeps the current value
- set `accept_language` to an empty string to stop sending the header; omit the field to retain the current setting
- `category_id` must be one of the user's categories
- a successful update resets `parsing_error_count` and `parsing_error_message`

#### `DELETE /v1/feeds/{feedID}`

Deletes a feed and its entries. Returns `204`, or `404`.

#### `PUT /v1/feeds/{feedID}/refresh`

Refreshes a feed and waits for the result. Returns `204`.

Optional query parameters:

- `force=true`: ignores the HTTP cache and processes entries that are already stored again, like the forced refresh of the web interface

Fetch and parse errors return `500` with the error message.

#### `PUT /v1/feeds/refresh`

Queues a background refresh of all the user's feeds. Returns `204` immediately.

The same rules as `PUT /v1/categories/{categoryID}/refresh` apply: only feeds that are due are refreshed, and disabled or failing feeds are skipped.

#### `PUT /v1/feeds/{feedID}/mark-all-as-read`

Marks as read the unread entries of the feed that were published before the request. Returns `204`.

#### `GET /v1/feeds/{feedID}/icon`

Returns the feed icon as an icon object. Returns `404` when the feed has no icon.

#### `GET /v1/feeds/{feedID}/entries`

Returns the entries of a feed. See [Entry filters](#entry-filters) for the query parameters and `GET /v1/entries` for the response.

#### `GET /v1/feeds/{feedID}/entries/{entryID}`

Returns one entry of the feed as an entry object. Returns `404` when the entry does not exist or is not in this feed.

#### `POST /v1/feeds/{feedID}/entries/import`

Adds an entry to an existing feed, for example to save a link that the feed never published.

Request body:

```json
{
  "url": "https://example.org/article",
  "title": "Article title",
  "content": "<p>Article content</p>",
  "author": "Alice",
  "comments_url": "https://example.org/article#comments",
  "published_at": 1764583200,
  "status": "unread",
  "starred": true,
  "tags": ["saved"],
  "external_id": "article-42"
}
```

Fields:

- `url`: required
- `title`: defaults to `url`
- `content`: HTML, sanitized like feed content
- `published_at`: Unix timestamp in seconds. Defaults to the current time.
- `status`: `read` or `unread`. Defaults to `read`.
- `starred`: boolean
- `external_id`: deduplication key. Defaults to `url`.

Response:

```json
{
  "id": 3
}
```

Rules:

- returns `201` when the entry is created, and `200` with the existing ID when the feed already has an entry with the same `external_id`, or the same `url` when `external_id` is empty
- `status` and `starred` are applied in both cases
- an unknown feed returns `400` `feed does not exist`, not `404`
- an entry deleted by `flush-history` cannot be imported again: `400` `store: entry is tombstoned`

### Subscription discovery

#### `POST /v1/discover`

Finds the feeds published by a website. The URL can be a web page or a feed.

Request body:

```json
{
  "url": "https://example.org/"
}
```

Optional fields, applied when fetching the URL: `user_agent`, `accept_language`, `cookie`, `username`, `password`, `proxy_url`, `fetch_via_proxy`, `allow_self_signed_certificates`, `disable_http2`.

Response:

```json
[
  {
    "title": "Example Feed",
    "url": "https://example.org/feed.xml",
    "type": "rss"
  }
]
```

Notes:

- `type` is `rss`, `atom`, `rdf` or `json`
- when `url` is itself a feed, the result has one item whose title is the URL
- when the user has enabled the RSS-Bridge integration, RSS-Bridge is also queried
- returns `404` when no feed is found
- returns `400` when `url` is not an absolute `http` or `https` URL or when `accept_language` contains characters outside printable ASCII
- fetch errors return `500`

### Entries

#### `GET /v1/entries`

Returns the user's entries. See [Entry filters](#entry-filters) for the query parameters.

```bash
curl -H "X-Auth-Token: your-api-key" \
  "https://miniflux.example.org/v1/entries?status=unread&direction=desc&limit=10"
```

Response:

```json
{
  "total": 2,
  "entries": [
    {
      "id": 2,
      "title": "Second post",
      "status": "unread"
    }
  ]
}
```

- `entries` holds full entry objects, shortened here
- `total` is the number of entries that match the filters, without `limit` and `offset`

#### `GET /v1/entries/ids`

Returns only the IDs of the matching entries. It is meant for synchronization clients that need many IDs at once. See [Entry filters](#entry-filters) for the query parameters and the stricter validation.

```json
{
  "total": 2,
  "entry_ids": [2, 1]
}
```

`entry_ids` is an empty array when nothing matches.

#### `PUT /v1/entries`

Changes the status, the starred flag, or both, for several entries. Returns `204`.

```json
{
  "entry_ids": [1, 2],
  "status": "read",
  "starred": true
}
```

Rules:

- `entry_ids` cannot be empty
- at least one of `status` and `starred` is required
- IDs that do not belong to the user are ignored

#### `GET /v1/entries/{entryID}`

Returns one entry object, or `404`.

#### `PUT /v1/entries/{entryID}`

Changes the title or the content of an entry. Returns `201` with the updated entry object.

```json
{
  "title": "Edited title",
  "content": "<p>Edited content</p>"
}
```

Rules:

- both fields are optional, but cannot be empty strings
- `content` is sanitized like feed content
- the reading time is recalculated when the user shows reading times
- the request body is validated before the entry ID, so an invalid body returns `400` even for an unknown entry

#### `PUT /v1/entries/{entryID}/bookmark` and `PUT /v1/entries/{entryID}/star`

Both paths toggle the starred flag of the entry. Returns `204`, or `404`.

#### `POST /v1/entries/{entryID}/share`

Makes the entry public at `BASE_URL/share/<share_code>`.

```json
{
  "share_code": "777e9f1ed02e721c9df91aa3f68a26cf62f2ec79"
}
```

Returns `201` when the share code is created, and `200` with the same code when the entry is already shared.

#### `DELETE /v1/entries/{entryID}/share`

Removes the share code. Returns `204`, also when the entry was not shared, or `404` when the entry does not exist.

#### `POST /v1/entries/{entryID}/save`

Sends the entry to the third-party services the user has enabled, such as Wallabag, Pinboard or Linkding. Returns `202` without a body. The services are called in the background, so failures are only logged.

Returns `400` `no third-party integration enabled` when no such service is enabled.

#### `GET /v1/entries/{entryID}/fetch-content`

Downloads the original web page of the entry and extracts its content, using the feed's scraper rules, user agent, `Accept-Language` setting and cookie. The configured `Accept-Language` is omitted for destinations outside the sites of the feed URL and `site_url`.

Optional query parameters:

- `update_content=true`: also saves the new content in the entry

Response:

```json
{
  "content": "<h1>First post</h1><p>The full text of the first post.</p>",
  "reading_time": 1
}
```

Fetch and extraction errors return `500`.

#### `PUT /v1/flush-history` and `DELETE /v1/flush-history`

Both methods delete the user's read entries that are neither starred nor shared. Returns `202` without a body. The deletion runs in the background.

Deleted entries are recorded so that later refreshes do not add them back.

### Enclosures

#### `GET /v1/enclosures/{enclosureID}`

Returns one enclosure object, or `404`.

#### `PUT /v1/enclosures/{enclosureID}`

Saves the playback position of an enclosure. Returns `204`.

```json
{
  "media_progression": 42
}
```

`media_progression` is in seconds and cannot be negative.

### Icons

#### `GET /v1/icons/{iconID}`

Returns an icon object. Only icons used by the user's feeds are returned. Use `icon.icon_id` from a feed object to find the ID.

### OPML

#### `GET /v1/export`

Returns the user's feeds as an OPML 2.0 document, with the content type `text/xml; charset=utf-8`.

- categories become top-level outlines
- feed settings are exported as attributes in the `https://miniflux.app/opml` namespace, such as `miniflux:crawler="true"`

#### `POST /v1/import`

Imports an OPML document. Send the document as the raw request body, not as a form upload.

```bash
curl -H "X-Auth-Token: your-api-key" --data-binary @feeds.opml \
  https://miniflux.example.org/v1/import
```

Response, with status `201`:

```json
{
  "message": "Feeds imported successfully",
  "created": 1,
  "existing": 1,
  "skipped": [
    {
      "feed_url": "ftp://example.org/feed.xml",
      "error": "Invalid feed URL."
    }
  ]
}
```

Rules:

- `existing` counts the feeds the user is already subscribed to
- `skipped` lists the feeds that failed validation. It is an empty array when none failed.
- feeds are created without being fetched. Their entries appear after the next scheduled refresh.
- an outline's category is matched by title and created if missing. Feeds outside a category go to the user's first category.
- an invalid document returns `400`, for example `opml: invalid document: no opml element found`

### Integrations

#### `GET /v1/integrations/status`

Tells whether the user has enabled at least one third-party service that `POST /v1/entries/{entryID}/save` can send entries to.

```json
{
  "has_integrations": true
}
```

### Version

#### `GET /v1/version`

Returns build information.

```json
{
  "version": "2.3.6",
  "commit": "e5b69b41",
  "build_date": "2026-12-04T04:41:37Z",
  "go_version": "go1.27.4",
  "compiler": "gc",
  "arch": "amd64",
  "os": "linux"
}
```

## Endpoints outside `/v1`

These health check endpoints are not part of this package. They need no authentication and return `OK` with `200`:

- `GET BASE_URL/healthcheck`: returns `503` when the database is unreachable
- `/liveness` and `/healthz`: always at the server root, ignoring the base path
- `/readiness` and `/readyz`: always at the server root, and return `503` when the database is unreachable

The historical `GET /version` endpoint was removed. Use `GET /v1/version`.

## Client libraries

- Go: the [`client`](../../client) package of this repository, imported as `miniflux.app/v2/client`
- Python: <https://github.com/miniflux/python-client>, published on PyPI as `miniflux`
