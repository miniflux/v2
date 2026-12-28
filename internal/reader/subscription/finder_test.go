// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package subscription

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/reader/fetcher"
)

func TestFindYoutubeFeed(t *testing.T) {
	type testResult struct {
		websiteURL     string
		feedURLs       []string
		discoveryError bool
	}

	scenarios := []testResult{
		// Video URL
		{
			websiteURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			feedURLs:   []string{},
		},
		// Video URL with position argument
		{
			websiteURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1",
			feedURLs:   []string{},
		},
		// Video URL with position argument
		{
			websiteURL: "https://www.youtube.com/watch?t=1&v=dQw4w9WgXcQ",
			feedURLs:   []string{},
		},
		// Channel URL
		{
			websiteURL: "https://www.youtube.com/channel/UC-Qj80avWItNRjkZ41rzHyw",
			feedURLs: []string{
				"https://www.youtube.com/feeds/videos.xml?channel_id=UC-Qj80avWItNRjkZ41rzHyw",
				"https://www.youtube.com/feeds/videos.xml?playlist_id=UULF-Qj80avWItNRjkZ41rzHyw",
				"https://www.youtube.com/feeds/videos.xml?playlist_id=UUSH-Qj80avWItNRjkZ41rzHyw",
				"https://www.youtube.com/feeds/videos.xml?playlist_id=UULV-Qj80avWItNRjkZ41rzHyw",
			},
		},
		// Channel URL with name
		{
			websiteURL: "https://www.youtube.com/@ABCDEFG",
			feedURLs:   []string{},
		},
		// Playlist URL
		{
			websiteURL: "https://www.youtube.com/playlist?list=PLOOwEPgFWm_NHcQd9aCi5JXWASHO_n5uR",
			feedURLs:   []string{"https://www.youtube.com/feeds/videos.xml?playlist_id=PLOOwEPgFWm_NHcQd9aCi5JXWASHO_n5uR"},
		},
		// Playlist URL with video ID
		{
			websiteURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PLOOwEPgFWm_N42HlCLhqyJ0ZBWr5K1QDM",
			feedURLs:   []string{"https://www.youtube.com/feeds/videos.xml?playlist_id=PLOOwEPgFWm_N42HlCLhqyJ0ZBWr5K1QDM"},
		},
		// Playlist URL with video ID and index argument
		{
			websiteURL: "https://www.youtube.com/watch?v=6IutBmRJNLk&list=PLOOwEPgFWm_NHcQd9aCi5JXWASHO_n5uR&index=4",
			feedURLs:   []string{"https://www.youtube.com/feeds/videos.xml?playlist_id=PLOOwEPgFWm_NHcQd9aCi5JXWASHO_n5uR"},
		},
		// Empty playlist ID parameter
		{
			websiteURL: "https://www.youtube.com/playlist?list=",
			feedURLs:   []string{},
		},
		// Non-Youtube URL
		{
			websiteURL: "https://www.example.com/channel/UC-Qj80avWItNRjkZ41rzHyw",
			feedURLs:   []string{},
		},
		// Invalid URL
		{
			websiteURL:     "https://example|org/",
			feedURLs:       []string{},
			discoveryError: true,
		},
	}

	for _, scenario := range scenarios {
		subscriptions, localizedError := NewSubscriptionFinder(nil).findSubscriptionsFromYouTube(scenario.websiteURL)
		if scenario.discoveryError {
			if localizedError == nil {
				t.Fatalf(`Parsing an invalid URL should return an error`)
			}
		}

		if len(scenario.feedURLs) == 0 {
			if len(subscriptions) > 0 {
				t.Fatalf(`Parsing an invalid URL should not return any subscription: %q -> %v`, scenario.websiteURL, subscriptions)
			}
		} else {
			if localizedError != nil {
				t.Fatalf(`Parsing a correctly formatted YouTube playlist or channel page should not return any error: %v`, localizedError)
			}

			if len(subscriptions) != len(scenario.feedURLs) {
				t.Fatalf(`Incorrect number of subscriptions returned, expected %d, got %d`, len(scenario.feedURLs), len(subscriptions))
			}

			for i := range scenario.feedURLs {
				if subscriptions[i].URL != scenario.feedURLs[i] {
					t.Errorf(`Unexpected feed, got %s, instead of %s`, subscriptions[i].URL, scenario.feedURLs[i])
				}
			}
		}
	}
}

func TestParseWebPageWithRssFeed(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/rss" rel="alternate" type="application/rss+xml" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Some Title" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/rss" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "rss" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithAtomFeed(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/atom.xml" rel="alternate" type="application/atom+xml" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Some Title" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/atom.xml" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "atom" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithJSONFeed(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/feed.json" rel="alternate" type="application/feed+json" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Some Title" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/feed.json" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "json" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithOldJSONFeedMimeType(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/feed.json" rel="alternate" type="application/json" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Some Title" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/feed.json" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "json" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithJSONFeedWpJsonIgnored(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link rel="https://api.w.org/" href="https://example.org/wp-json/" />
			<link rel="alternate" title="JSON" type="application/json" href="https://example.org/wp-json/wp/v2/posts/123456" />
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 0 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}
}

func TestParseWebPageWithRelativeFeedURL(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="/feed.json" rel="alternate" type="application/feed+json" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Some Title" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/feed.json" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "json" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestFindSubscriptionsWithRelativeFeedURLAfterRedirect(t *testing.T) {
	t.Setenv("FETCHER_ALLOW_PRIVATE_NETWORKS", "1")

	previousOptions := config.Opts
	t.Cleanup(func() { config.Opts = previousOptions })

	var err error
	config.Opts, err = config.NewConfigParser().ParseEnvironmentVariables()
	if err != nil {
		t.Fatalf(`Unable to parse the configuration: %v`, err)
	}

	mux := http.NewServeMux()
	mux.Handle("/blog", http.RedirectHandler("/blog/", http.StatusMovedPermanently))
	mux.HandleFunc("/blog/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><head><link href="feed.xml" rel="alternate" type="application/rss+xml"></head></html>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	subscriptions, localizedError := NewSubscriptionFinder(fetcher.NewRequestBuilder()).FindSubscriptions(server.URL+"/blog", "", "")
	if localizedError != nil {
		t.Fatalf(`Unexpected error: %v`, localizedError.Error())
	}

	if len(subscriptions) != 1 {
		t.Fatalf(`Incorrect number of subscriptions returned: %d`, len(subscriptions))
	}

	if expected := server.URL + "/blog/feed.xml"; subscriptions[0].URL != expected {
		t.Errorf(`Incorrect subscription URL, got %q, expected %q`, subscriptions[0].URL, expected)
	}
}

func TestParseWebPageWithEmptyTitle(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="/feed.json" rel="alternate" type="application/feed+json">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "http://example.org/feed.json" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/feed.json" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "json" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithMultipleFeeds(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/atom.xml" rel="alternate" type="application/atom+xml" title="Atom Feed">
			<link href="http://example.org/feed.json" rel="alternate" type="application/json" title="JSON Feed">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 2 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}
}

func TestParseWebPageWithDuplicatedFeeds(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href="http://example.org/feed.xml" rel="alternate" type="application/rss+xml" title="Feed A">
			<link href="http://example.org/feed.xml" rel="alternate" type="application/rss+xml" title="Feed B">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 1 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}

	if subscriptions[0].Title != "Feed A" {
		t.Errorf(`Incorrect subscription title: %q`, subscriptions[0].Title)
	}

	if subscriptions[0].URL != "http://example.org/feed.xml" {
		t.Errorf(`Incorrect subscription URL: %q`, subscriptions[0].URL)
	}

	if subscriptions[0].Type != "rss" {
		t.Errorf(`Incorrect subscription type: %q`, subscriptions[0].Type)
	}
}

func TestParseWebPageWithEmptyFeedURL(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link href rel="alternate" type="application/feed+json" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 0 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}
}

func TestParseWebPageWithNoHref(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link rel="alternate" type="application/feed+json" title="Some Title">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	subscriptions := NewSubscriptionFinder(nil).findSubscriptionsFromWebPage("http://example.org/", doc)

	if len(subscriptions) != 0 {
		t.Fatal(`Incorrect number of subscriptions returned`)
	}
}

func TestFindCanonicalURL(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
			<link rel="canonical" href="https://example.org/canonical-page">
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	canonicalURL := NewSubscriptionFinder(nil).findCanonicalURL("https://example.org/page", "http://example.org", doc)
	if canonicalURL != "https://example.org/canonical-page" {
		t.Errorf(`Unexpected canonical URL, got %q, expected %q`, canonicalURL, "https://example.org/canonical-page")
	}
}

func TestFindCanonicalURLNotFound(t *testing.T) {
	htmlPage := `
	<!doctype html>
	<html>
		<head>
		</head>
		<body>
		</body>
	</html>`
	doc, shouldNeverHappenErr := parseHTMLDocument("text/html", []byte(htmlPage))
	if shouldNeverHappenErr != nil {
		t.Fatalf(`Unable to parse the HTML: %v`, shouldNeverHappenErr)
	}

	canonicalURL := NewSubscriptionFinder(nil).findCanonicalURL("https://example.org/page", "https://example.org", doc)
	if canonicalURL != "https://example.org/page" {
		t.Errorf(`Expected effective URL when canonical not found, got %q`, canonicalURL)
	}
}

func TestFindGitHubFeed(t *testing.T) {
	type testResult struct {
		websiteURL     string
		feedURLs       []string
		discoveryError bool
	}

	scenarios := []testResult{
		// User profile.
		{
			websiteURL: "https://github.com/jvoisin",
			feedURLs:   []string{"https://github.com/jvoisin.atom"},
		},
		// Organization profile.
		{
			websiteURL: "https://github.com/miniflux",
			feedURLs:   []string{"https://github.com/miniflux.atom"},
		},
		// User profile with a trailing slash.
		{
			websiteURL: "https://github.com/jvoisin/",
			feedURLs:   []string{"https://github.com/jvoisin.atom"},
		},
		// User profile served from the www subdomain.
		{
			websiteURL: "https://www.github.com/jvoisin",
			feedURLs:   []string{"https://github.com/jvoisin.atom"},
		},
		// Repository.
		{
			websiteURL: "https://github.com/miniflux/v2",
			feedURLs: []string{
				"https://github.com/miniflux/v2/commits.atom",
				"https://github.com/miniflux/v2/releases.atom",
				"https://github.com/miniflux/v2/tags.atom",
			},
		},
		// Repository with a trailing slash.
		{
			websiteURL: "https://github.com/miniflux/v2/",
			feedURLs: []string{
				"https://github.com/miniflux/v2/commits.atom",
				"https://github.com/miniflux/v2/releases.atom",
				"https://github.com/miniflux/v2/tags.atom",
			},
		},
		// Deeper repository URL (e.g. a specific file or subpage) has no
		// dedicated feed.
		{
			websiteURL: "https://github.com/miniflux/v2/blob/main/README.md",
			feedURLs:   []string{},
		},
		// Arbitrary deep path that does not map to a repository has no feed.
		{
			websiteURL: "https://github.com/jvoisin/mat2/test/something/wrong/lol",
			feedURLs:   []string{},
		},
		// GitHub root page has no feed.
		{
			websiteURL: "https://github.com/",
			feedURLs:   []string{},
		},
		{
			websiteURL: "https://github.com",
			feedURLs:   []string{},
		},
		// Non-GitHub URL.
		{
			websiteURL: "https://example.org/jvoisin",
			feedURLs:   []string{},
		},
		// A domain that merely ends with github.com must not be treated as GitHub.
		{
			websiteURL: "https://notgithub.com/jvoisin",
			feedURLs:   []string{},
		},
		// Invalid URL.
		{
			websiteURL:     "https://github|com/",
			feedURLs:       []string{},
			discoveryError: true,
		},
	}

	for _, scenario := range scenarios {
		subscriptions, localizedError := NewSubscriptionFinder(nil).findSubscriptionsFromGitHub(scenario.websiteURL)
		if scenario.discoveryError {
			if localizedError == nil {
				t.Fatalf(`Parsing an invalid URL should return an error`)
			}
			continue
		}

		if localizedError != nil {
			t.Fatalf(`Parsing a GitHub URL should not return any error: %q -> %v`, scenario.websiteURL, localizedError)
		}

		if len(subscriptions) != len(scenario.feedURLs) {
			t.Fatalf(`Incorrect number of subscriptions returned for %q, expected %d, got %d`, scenario.websiteURL, len(scenario.feedURLs), len(subscriptions))
		}

		for i := range scenario.feedURLs {
			if subscriptions[i].URL != scenario.feedURLs[i] {
				t.Errorf(`Unexpected feed for %q, got %s, instead of %s`, scenario.websiteURL, subscriptions[i].URL, scenario.feedURLs[i])
			}
		}
	}
}
