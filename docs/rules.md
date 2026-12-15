# Filter, Rewrite, and Scraper Rules

Rules are defined for each feed on the feed edit page. Entry filtering rules can also be defined for all feeds on the Settings page.

- [Feed Filtering Rules](#feed-filtering-rules)
- [Entry Filtering Rules](#entry-filtering-rules)
- [Content Rewrite Rules](#content-rewrite-rules)
- [URL Rewrite Rules](#url-rewrite-rules)
- [Scraper Rules](#scraper-rules)

When a feed is refreshed, each entry goes through these steps:

1. Filtering rules
2. URL rewrite rules
3. Scraper rules, for new entries when "Fetch original content" is enabled
4. Content rewrite rules
5. Filtering rules again, if the original content was fetched

Ignored entries are not saved. Invalid rules are rejected when you save the form.

## Feed Filtering Rules

The fields "Regex-Based Blocking Filters" and "Regex-Based Keep Filters" take one regex ([RE2 syntax](https://golang.org/s/re2syntax)). The regex is matched against the entry title, URL, author, and tags.

- Blocking filter: entries that match are ignored.
- Keep filter: only entries that match are kept. This filter is not used when [entry allow rules](#entry-filtering-rules) are defined.

For example, `(?i)miniflux` matches all entries with "Miniflux" in the title, case insensitive.

## Entry Filtering Rules

There are two fields:

- "Entry Blocking Rules": entries that match one of the rules are ignored.
- "Entry Allow Rules": only entries that match one of the rules are kept.

After you remove a feed's entry blocking rule, Miniflux can retrieve previously blocked entries when it refreshes and reprocesses the feed. The source feed must still include those entries.

### Format

One rule per line:

```
FieldName=RegEx
FieldName=RegEx
```

- The regex uses the [RE2 syntax](https://golang.org/s/re2syntax).
- A field can be used in several rules.
- Rules are checked in order. The first match wins.

Fields:

| Field | Matches |
| --- | --- |
| `EntryTitle` | Title |
| `EntryURL` | URL |
| `EntryCommentsURL` | Comments URL |
| `EntryContent` | Content |
| `EntryAuthor` | Author |
| `EntryTag` | Any tag |
| `EntryDate` | Publication date, with a date pattern instead of a regex |

### Date Patterns

| Pattern | Matches entries |
| --- | --- |
| `future` | Published in the future |
| `before:YYYY-MM-DD` | Published before the date |
| `after:YYYY-MM-DD` | Published after the date |
| `between:YYYY-MM-DD,YYYY-MM-DD` | Published between the two dates |
| `max-age:duration` | Older than the duration, for example `max-age:30d` |

- Dates are midnight UTC. `before:2024-01-01` matches entries published before January 1st, 2024 at 00:00 UTC.
- Durations use the units `d`, `h`, `m`, `s`, `ms`, `us` (or `µs`), and `ns`.
- Days can't be combined with other units: `7d` works, `1d12h` doesn't. Use `36h` instead.

### Examples

Blocking rules:

```
EntryDate=future
EntryDate=before:2024-01-01
EntryDate=max-age:30d
EntryTitle=(?i)miniflux
EntryTitle=(?i)\b(save|take|get)\s+\$\d{2,5}\b
EntryTitle=(?i)\$\d{2,5}\s+(off|discount)\b
EntryTitle=(?i)\bbest\s+.*\bdeals?\b
EntryTitle=(?i)\bgift\s+(guide|ideas|list)\b
```

- Entries published in the future
- Entries published before 2024
- Entries older than 30 days
- "Miniflux" in the title
- "Save $50", "Get $100" in the title
- "$50 off" in the title
- "Best ... Deals" in the title
- Gift guides and lists

Allow rules:

```
EntryDate=between:2024-01-01,2025-01-01
EntryTag=(?i)^golang$
```

- Entries published in 2024
- Entries with the tag "golang"

### Processing Order

1. Global entry blocking rules
2. Feed entry blocking rules
3. Feed regex-based blocking filter
4. Global and feed entry allow rules. When there is at least one allow rule, entries that don't match any of them are ignored.
5. Feed regex-based keep filter, only when there are no entry allow rules

## Content Rewrite Rules

Content rewrite rules change the entry content or title. For example, `add_image_title` shows the title of comic images like [xkcd](https://xkcd.com/) below the image, which is useful on mobile devices where you can't hover over the image.

Enter the rules in the field "Content Rewrite Rules", separated by commas:

```
add_dynamic_image,remove(".ads, .related"),replace_title("^\\[Sponsored\\] "|"")
```

- Arguments are in double quotes.
- Backslashes must be doubled: write `"\\d+"` for the regex `\d+`.
- Your rules replace the [predefined rules](../internal/reader/rewrite/content_rewrite_rules.go) for the website.

Rules:

- `add_castopod_episode`: Adds the Castopod player of the episode above the content.
- `add_dynamic_iframe`: Adds the videos that the website loads with JavaScript (`data-src` and similar attributes).
- `add_dynamic_image`: Adds the best quality images that the website loads with JavaScript (lazy loading, responsive images).
- `add_enclosure_links`: Adds the list of enclosure links below the content.
- `add_hn_links_using_hack`: Adds a link to open each Hacker News link with the Hack app.
- `add_hn_links_using_opener`: Adds a link to open each Hacker News link with the Opener app.
- `add_image_title`: Adds the `title` attribute of each image as a caption below the image.
- `add_invidious_video`: Adds the video player above the content when the entry URL is an Invidious `/watch?v=` page.
- `add_mailto_subject`: Adds the subject of `mailto:` links after the link text.
- `add_youtube_video`: Adds the YouTube player above the content when the entry URL is a YouTube video or short. Predefined for youtube.com. The player URL can be changed with [`YOUTUBE_EMBED_URL_OVERRIDE`](configuration.md#youtube_embed_url_override).
- `add_youtube_video_from_id`: Adds a YouTube player for each `youtube_id` found in the content.
- `add_youtube_video_using_invidious_player`: Same as `add_youtube_video`, with the Invidious instance set by [`INVIDIOUS_INSTANCE`](configuration.md#invidious_instance).
- `base64_decode` or `base64_decode(".selector")`: Decodes the base64 text of the elements that match the selector, or of the whole content without a selector. Text that isn't valid base64 is kept as is.
- `convert_text_links` or `convert_text_link`: Converts URLs in plain text to links. Useful for non-HTML content.
- `fix_ghost_cards`: Converts [Ghost](https://ghost.org) bookmark cards to links. Consecutive cards become a list.
- `fix_medium_images`: Fixes Medium images that are rendered with JavaScript.
- `nl2br`: Converts new lines to `<br>`. Useful for non-HTML content.
- `remove(".selector, #another_selector")`: Removes the elements that match the CSS selector.
- `remove_clickbait`: Converts the title to title case: "THIS WILL SHOCK YOU" becomes "This Will Shock You".
- `remove_img_blur_params`: Removes the query string of image URLs with a `blur` parameter.
- `remove_tables`: Removes tables and keeps their content. Useful for email newsletters.
- `replace("search"|"replacement")`: Replaces text in the content. The search term is a regex. The replacement can use `$1`, `$2`, etc.
- `replace_title("search"|"replacement")`: Same as `replace`, for the title.
- `use_noscript_figure_images`: Replaces the images of `<figure>` elements with the image in their `<noscript>` element.

Miniflux also adds a PDF link above the content when the entry URL ends with `.pdf`.

## URL Rewrite Rules

URL rewrite rules change the entry URL. The new URL is saved, and it's used to fetch the original content.

Enter the rule in the field "URL Rewrite Rules":

```
rewrite("regex"|"replacement")
```

- Only one rule per feed.
- The regex uses the [RE2 syntax](https://golang.org/s/re2syntax). The replacement can use `$1`, `$2`, etc.
- Backslashes are written as is, unlike in content rewrite rules.

For example, some NPR articles show a cookie consent dialog instead of the content. This rule rewrites `https://www.npr.org/sections/money/2021/05/18/997501946/the-case-for-universal-pre-k-just-got-stronger` to `https://text.npr.org/997501946`:

```
rewrite("^https://www\.npr\.org/(?:sections/[^/]+/)?\d{4}/\d{2}/\d{2}/(\d+)/.*$"|"https://text.npr.org/$1")
```

The predefined scraper rule for npr.org is not used for text.npr.org. Add a [scraper rule](#scraper-rules) if the readability algorithm doesn't find the content.

Heise splits some articles into several pages. This rule adds `?seite=all` to get the full article:

```
rewrite("(.*?\.html)"|"$1?seite=all")
```

## Scraper Rules

When adding or editing a feed, set **Accept-Language** to request a language from the source website, for example `it-IT,it;q=0.9,en;q=0.8`. Leave it empty to omit the header. This setting does not change the interface language or the User-Agent.

Miniflux sends the header only to the site of the discovery URL during discovery, or the site of the feed URL when fetching the feed. When downloading an original article, automatically or manually, it also sends the header to the feed's publisher site (its Website URL). A site includes the exact host and hosts sharing its registrable domain, such as `feeds.example.org` and `www.example.org`. Initial requests and redirects to unrelated sites omit the header.

When a feed contains only a summary, Miniflux can fetch the original web page and extract the content. This happens for new entries when "Fetch original content" is enabled on the feed, or when you click "Download" on an entry.

Without a scraper rule, Miniflux uses its readability algorithm to find the content. With a rule, it keeps the elements that match the CSS selectors, in the order of the page.

| CSS Selector | Description |
| --- | --- |
| `div#articleBody` | The `div` element with the ID `articleBody` |
| `div.content` | All `div` elements with the class `content` |
| `article, div.article` | Use a comma to define several selectors |

- Selectors use the syntax supported by [Cascadia](https://github.com/andybalholm/cascadia).
- Your rules replace the [predefined rules](../internal/reader/scraper/rules.go) for the website. Predefined rules are matched on the host name without `www.`. You can contribute to keep them up to date.
- Rules are only used when the page is on the same host as the entry URL. If the entry URL redirects to another host, Miniflux uses the readability algorithm.
