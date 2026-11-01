// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestCreateFeedEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)
	category, err := regularUserClient.CreateCategory("My category")
	if err != nil {
		t.Fatal(err)
	}

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:    fixture.FeedURL,
		CategoryID: category.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	if feedID == 0 {
		t.Errorf(`Unexpected feed ID: got %d, want nonzero`, feedID)
	}
}

func TestCannotCreateDuplicatedFeed(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	fixture.Subscribe(t, regularUserClient)

	_, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL: fixture.FeedURL,
	})
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a duplicate feed: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestFeedCreationWithoutCategoryReturnsBadRequest(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)
	categories, err := regularUserClient.Categories()
	if err != nil {
		t.Fatal(err)
	}

	for _, category := range categories {
		if err := regularUserClient.DeleteCategory(category.ID); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("REST API", func(t *testing.T) {
		_, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: fixture.FeedURL})
		if !errors.Is(err, miniflux.ErrBadRequest) {
			t.Errorf(`Creating a feed without a category: got error %v, want %v`, err, miniflux.ErrBadRequest)
		}
	})

	t.Run("OPML import", func(t *testing.T) {
		data := `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
	<body>
		<outline title="Test" text="Test" xmlUrl="` + fixture.FeedURL + `"></outline>
	</body>
</opml>`

		err := regularUserClient.Import(io.NopCloser(strings.NewReader(data)))
		if !errors.Is(err, miniflux.ErrBadRequest) {
			t.Errorf(`Importing a feed without a category: got error %v, want %v`, err, miniflux.ErrBadRequest)
		}
	})
}

func TestCreateFeedWithNonexistentCategory(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	_, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:    fixture.FeedURL,
		CategoryID: nonexistentID,
	})
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a feed with a nonexistent category: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestCreateFeedWithEmptyFeedURL(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL: "",
	})
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a feed with an empty URL: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestCreateFeedWithInvalidFeedURL(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL: "invalid_feed_url",
	})
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a feed with an invalid URL: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestCreateDisabledFeed(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:  fixture.FeedURL,
		Disabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	feed, err := regularUserClient.Feed(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if !feed.Disabled {
		t.Errorf(`Unexpected disabled flag: got %t, want %t`, feed.Disabled, true)
	}
}

func TestCreateFeedWithDuplicateEntries(t *testing.T) {
	t.Parallel()

	// The first and third items have no GUID and share a link, and therefore the same entry hash.
	// Items are processed from the bottom of the document up, so the third item is kept.
	const feedContent = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
	<channel>
		<title>Duplicate Entries</title>
		<link>https://example.org/</link>
		<item>
			<title>Episode 2</title>
			<link>https://example.org/episode-2</link>
			<enclosure url="https://example.org/episode-2.mp3" length="1234" type="audio/mpeg"/>
		</item>
		<item>
			<title>Episode 1</title>
			<guid>episode-1</guid>
			<link>https://example.org/episode-1</link>
			<enclosure url="https://example.org/episode-1.mp3" length="5678" type="audio/mpeg"/>
		</item>
		<item>
			<title>Episode 2 (again)</title>
			<link>https://example.org/episode-2</link>
			<category>news</category>
			<enclosure url="https://example.org/episode-2-again.mp3" length="1234" type="audio/mpeg"/>
		</item>
	</channel>
</rss>`

	feedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		io.WriteString(w, feedContent)
	}))
	t.Cleanup(feedServer.Close)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: feedServer.URL + "/feed.xml"})
	if err != nil {
		t.Fatal(err)
	}

	result, err := regularUserClient.FeedEntries(feedID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 {
		t.Fatalf(`Expected 2 entries, got %d`, result.Total)
	}

	for _, entry := range result.Entries {
		if len(entry.Enclosures) != 1 {
			t.Fatalf(`Expected 1 enclosure for entry %q, got %d`, entry.Title, len(entry.Enclosures))
		}

		if entry.URL == "https://example.org/episode-2" {
			if entry.Title != "Episode 2 (again)" {
				t.Errorf(`Unexpected title for the duplicated entry: %q`, entry.Title)
			}
			if entry.Enclosures[0].URL != "https://example.org/episode-2-again.mp3" {
				t.Errorf(`Unexpected enclosure URL for the duplicated entry: %q`, entry.Enclosures[0].URL)
			}
			if len(entry.Tags) != 1 || entry.Tags[0] != "news" {
				t.Errorf(`Unexpected tags for the duplicated entry: %v`, entry.Tags)
			}
		}
	}
}

func TestCreateFeedWithDisabledHTTPCache(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:         fixture.FeedURL,
		IgnoreHTTPCache: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	feed, err := regularUserClient.Feed(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if !feed.IgnoreHTTPCache {
		t.Errorf(`Unexpected ignore HTTP cache flag: got %t, want %t`, feed.IgnoreHTTPCache, true)
	}
}

func TestCreateFeedWithScraperRule(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:      fixture.FeedURL,
		ScraperRules: "article",
	})
	if err != nil {
		t.Fatal(err)
	}

	feed, err := regularUserClient.Feed(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if feed.ScraperRules != "article" {
		t.Errorf(`Unexpected scraper rules: got %q, want %q`, feed.ScraperRules, "article")
	}
}

func TestUpdateFeedEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	feedUpdateRequest := &miniflux.FeedModificationRequest{
		FeedURL: new("https://example.org/feed.xml"),
	}

	updatedFeed, err := regularUserClient.UpdateFeed(feedID, feedUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedFeed.FeedURL != "https://example.org/feed.xml" {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, updatedFeed.FeedURL, "https://example.org/feed.xml")
	}
}

func TestCannotHaveDuplicateFeedWhenUpdatingFeed(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)
	otherFixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	fixture.Subscribe(t, regularUserClient)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL: otherFixture.FeedURL,
	})
	if err != nil {
		t.Fatal(err)
	}

	feedUpdateRequest := &miniflux.FeedModificationRequest{
		FeedURL: new(fixture.FeedURL),
	}

	if _, err := regularUserClient.UpdateFeed(feedID, feedUpdateRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating a feed to a duplicate URL: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestUpdateFeedWithInvalidCategory(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	feedUpdateRequest := &miniflux.FeedModificationRequest{
		CategoryID: new(nonexistentID),
	}

	if _, err := regularUserClient.UpdateFeed(feedID, feedUpdateRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating a feed with a nonexistent category: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestFeedRuleValidation(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	feedID := servertest.NewFeedFixture(t).Subscribe(t, regularUserClient)

	testCases := []struct {
		name   string
		create miniflux.FeedCreationRequest
		update miniflux.FeedModificationRequest
	}{
		{
			// Missing the second backslash in the search term makes this an invalid Go
			// string literal, which the rewrite rule parser must reject.
			name:   "malformed rewrite rule",
			create: miniflux.FeedCreationRequest{RewriteRules: `replace("\d+"|"x")`},
			update: miniflux.FeedModificationRequest{RewriteRules: new(`replace("\d+"|"x")`)},
		},
		{
			// The rule is well formed, but "[invalid" is an unterminated character class,
			// so the search term is not a valid regexp.
			name:   "invalid URL rewrite rule",
			create: miniflux.FeedCreationRequest{UrlRewriteRules: `rewrite("[invalid"|"x")`},
			update: miniflux.FeedModificationRequest{UrlRewriteRules: new(`rewrite("[invalid"|"x")`)},
		},
		{
			// cascadia does not support a relative selector inside :has().
			name:   "invalid rewrite rule selector",
			create: miniflux.FeedCreationRequest{RewriteRules: `remove("div:has(> p)")`},
			update: miniflux.FeedModificationRequest{RewriteRules: new(`remove("div:has(> p)")`)},
		},
		{
			// cascadia does not support a relative selector inside :has().
			name:   "invalid scraper rules",
			create: miniflux.FeedCreationRequest{ScraperRules: `div:has(> p)`},
			update: miniflux.FeedModificationRequest{ScraperRules: new(`div:has(> p)`)},
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			// The URL must not be subscribed yet: a duplicate feed is rejected before its rules are checked.
			test.create.FeedURL = servertest.NewFeedFixture(t).FeedURL
			if _, err := regularUserClient.CreateFeed(&test.create); !errors.Is(err, miniflux.ErrBadRequest) {
				t.Errorf(`Creating a feed with the %s: got error %v, want %v`, test.name, err, miniflux.ErrBadRequest)
			}

			if _, err := regularUserClient.UpdateFeed(feedID, &test.update); !errors.Is(err, miniflux.ErrBadRequest) {
				t.Errorf(`Updating a feed with the %s: got error %v, want %v`, test.name, err, miniflux.ErrBadRequest)
			}
		})
	}
}

func TestMarkFeedAsReadEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	if err := regularUserClient.MarkFeedAsRead(feedID); err != nil {
		t.Fatal(err)
	}

	for _, entry := range servertest.FeedEntries(t, regularUserClient, feedID) {
		if entry.Status != miniflux.EntryStatusRead {
			t.Errorf(`Unexpected status of entry %d: got %q, want %q`, entry.ID, entry.Status, miniflux.EntryStatusRead)
		}
	}
}

func TestFetchCountersEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	counters, err := regularUserClient.FetchCounters()
	if err != nil {
		t.Fatal(err)
	}

	if value, ok := counters.ReadCounters[feedID]; ok && value != 0 {
		t.Errorf(`Unexpected read counter: got %d, want 0`, value)
	}

	if value, ok := counters.UnreadCounters[feedID]; !ok || value == 0 {
		t.Errorf(`Unexpected unread counter: got %d, want nonzero`, value)
	}
}

func TestDeleteFeedEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	if err := regularUserClient.DeleteFeed(feedID); err != nil {
		t.Fatal(err)
	}

	if _, err := regularUserClient.Feed(feedID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching a deleted feed: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestRefreshAllFeedsEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	if err := regularUserClient.RefreshAllFeeds(); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshFeedEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	if err := regularUserClient.RefreshFeed(feedID); err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.ForceRefreshFeed(feedID); err != nil {
		t.Fatal(err)
	}
}

func TestGetFeedEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	feed, err := regularUserClient.Feed(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if feed.ID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, feed.ID, feedID)
	}

	if feed.FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, feed.FeedURL, fixture.FeedURL)
	}

	if feed.SiteURL != fixture.WebsiteURL {
		t.Errorf(`Unexpected site URL: got %q, want %q`, feed.SiteURL, fixture.WebsiteURL)
	}

	if feed.Title != servertest.FeedTitle {
		t.Errorf(`Unexpected title: got %q, want %q`, feed.Title, servertest.FeedTitle)
	}
}

func TestGetFeedsEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	feeds, err := regularUserClient.Feeds()
	if err != nil {
		t.Fatal(err)
	}

	if len(feeds) != 1 {
		t.Fatalf(`Unexpected number of feeds: got %d, want 1`, len(feeds))
	}

	if feeds[0].ID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, feeds[0].ID, feedID)
	}

	if feeds[0].FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, feeds[0].FeedURL, fixture.FeedURL)
	}
}

func TestGetCategoryFeedsEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	category, err := regularUserClient.CreateCategory("My category")
	if err != nil {
		t.Fatal(err)
	}

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:    fixture.FeedURL,
		CategoryID: category.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	feeds, err := regularUserClient.CategoryFeeds(category.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(feeds) != 1 {
		t.Fatalf(`Unexpected number of feeds: got %d, want 1`, len(feeds))
	}

	if feeds[0].ID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, feeds[0].ID, feedID)
	}

	if feeds[0].FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, feeds[0].FeedURL, fixture.FeedURL)
	}
}
