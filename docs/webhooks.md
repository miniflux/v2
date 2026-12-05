# Webhooks

Miniflux can send new entries and saved entries to your own HTTP endpoint. Use it to extend Miniflux with your own scripts.

## Configuration

1. Go to **Settings > Integrations > Webhook**.
2. Check "Enable Webhooks" and enter the "Default Webhook URL".
3. Save. Miniflux generates the "Webhooks Secret" used to sign the requests.

- To send the events of one feed to another URL, set "Override webhook url" on the feed edit page.
- Disabling webhooks deletes the secret. A new one is generated when you enable them again.
- Requests to private and loopback addresses are blocked. Set [`INTEGRATION_ALLOW_PRIVATE_NETWORKS=1`](configuration.md#integration_allow_private_networks) to send webhooks to a server on your local network.

## Events

| Event | Sent when |
| --- | --- |
| `new_entries` | A feed refresh finds new entries. One request per feed. |
| `save_entry` | You save an entry in the web interface or with the REST API, or star it in a Fever or Google Reader client. |

## Request

- Method: `POST`
- `Content-Type: application/json`
- `User-Agent: Miniflux/<version>`
- `X-Miniflux-Event-Type`: the event type, also in the body
- `X-Miniflux-Signature`: the signature of the body

Miniflux doesn't retry failed requests. The timeout is 10 seconds. A response status of 400 or more is logged as an error.

## Signature

The signature is the HMAC-SHA256 of the request body with the webhook secret, in hexadecimal.

Example in PHP:

```php
// The secret is shown in Settings > Integrations > Webhook
$secret = 'c4fdaf87900b72777cbe8e97d17b97a87d28ae078a462ef4ac5f2541fcf00ce6';

$payload = file_get_contents('php://input');
$hmac = hash_hmac('sha256', $payload, $secret);

if (! hash_equals($hmac, $_SERVER['HTTP_X_MINIFLUX_SIGNATURE'])) {
    die('Incorrect signature!');
}
```

## HTTP Authentication

To protect your endpoint with HTTP Basic authentication, put the username and password in the URL: `https://username:password@webhook.example.org/`.

## New Entries Event

```
POST /your-webhook-endpoint HTTP/1.1
Content-Type: application/json
User-Agent: Miniflux/2.3.6
X-Miniflux-Event-Type: new_entries
X-Miniflux-Signature: 7ff170cfd8c173fd5084e0f51ee6ac3eae8acff443f11f9168961cebf836e38f

{
  "event_type": "new_entries",
  "feed": {
    "id": 8,
    "user_id": 1,
    "category_id": 2,
    "category": {
      "id": 2,
      "title": "News"
    },
    "feed_url": "https://example.org/feed.xml",
    "site_url": "https://example.org",
    "title": "Example website",
    "checked_at": "2023-09-10T12:48:43.428196-07:00"
  },
  "entries": [
    {
      "id": 231,
      "user_id": 1,
      "feed_id": 8,
      "status": "unread",
      "hash": "1163a93ef12741b558a3b86d7e975c4c1de0152f3439915ed185eb460e5718d7",
      "title": "Example",
      "url": "https://example.org/article",
      "comments_url": "",
      "published_at": "2023-08-17T19:29:22Z",
      "created_at": "2023-09-10T12:48:43.428196-07:00",
      "changed_at": "2023-09-10T12:48:43.428196-07:00",
      "content": "<p>Some HTML content</p>",
      "author": "John Doe",
      "share_code": "",
      "starred": false,
      "reading_time": 1,
      "enclosures": [
        {
          "id": 158,
          "user_id": 1,
          "entry_id": 231,
          "url": "https://example.org/podcast.mp3",
          "mime_type": "audio/mpeg",
          "size": 63451045,
          "media_progression": 0
        }
      ],
      "tags": ["Some category", "Another label"]
    }
  ]
}
```

## Save Entry Event

The entry includes its feed.

```
POST /your-webhook-endpoint HTTP/1.1
Content-Type: application/json
User-Agent: Miniflux/2.3.6
X-Miniflux-Event-Type: save_entry
X-Miniflux-Signature: 7ff170cfd8c173fd5084e0f51ee6ac3eae8acff443f11f9168961cebf836e38f

{
  "event_type": "save_entry",
  "entry": {
    "id": 592,
    "user_id": 1,
    "feed_id": 9,
    "status": "read",
    "hash": "ed97d338e7ea23fd82d14f0623c1953a22ddda32ce406f0cdfbd14632db8ff8b",
    "title": "Some example",
    "url": "https://example.org/article",
    "comments_url": "",
    "published_at": "2023-09-10T19:13:40Z",
    "created_at": "2023-09-10T20:06:23.000332Z",
    "changed_at": "2023-09-11T00:39:49.615812Z",
    "content": "<p>Some HTML content</p>",
    "author": "",
    "share_code": "",
    "starred": false,
    "reading_time": 1,
    "enclosures": [],
    "tags": [],
    "feed": {
      "id": 9,
      "user_id": 1,
      "category_id": 1,
      "category": {
        "id": 1,
        "title": "All"
      },
      "feed_url": "https://example.org/feed.xml",
      "site_url": "https://example.org",
      "title": "Example website",
      "checked_at": "2023-09-10T20:07:22.956279Z"
    }
  }
}
```
