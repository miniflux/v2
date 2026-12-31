// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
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

func TestCreateAndRefreshFeedWithAncientDatesKeepsEntryOrder(t *testing.T) {
	t.Parallel()

	// Entries 1 and 2 are dated in year 0 in UTC, which PostgreSQL stores as a BC date.
	const initialFeedContent = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<title>Ancient Dates</title>
	<id>urn:ancient-dates</id>
	<entry>
		<title>Entry 3</title>
		<id>urn:entry-3</id>
		<link href="https://example.org/entry-3"/>
		<updated>2026-01-01T00:00:00Z</updated>
	</entry>
	<entry>
		<title>Entry 2</title>
		<id>urn:entry-2</id>
		<link href="https://example.org/entry-2"/>
		<updated>0001-01-01T00:00:00+05:00</updated>
	</entry>
	<entry>
		<title>Entry 1</title>
		<id>urn:entry-1</id>
		<link href="https://example.org/entry-1"/>
		<updated>0000-12-31T00:00:00Z</updated>
	</entry>
</feed>`

	const refreshedFeedContent = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<title>Ancient Dates</title>
	<id>urn:ancient-dates</id>
	<entry>
		<title>Entry 5</title>
		<id>urn:entry-5</id>
		<link href="https://example.org/entry-5"/>
		<updated>2026-01-03T00:00:00Z</updated>
	</entry>
	<entry>
		<title>Entry 4</title>
		<id>urn:entry-4</id>
		<link href="https://example.org/entry-4"/>
		<updated>0000-06-01T00:00:00Z</updated>
	</entry>
	<entry>
		<title>Entry 3</title>
		<id>urn:entry-3</id>
		<link href="https://example.org/entry-3"/>
		<updated>2026-01-01T00:00:00Z</updated>
	</entry>
</feed>`

	var refreshed atomic.Bool
	feedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		if refreshed.Load() {
			io.WriteString(w, refreshedFeedContent)
		} else {
			io.WriteString(w, initialFeedContent)
		}
	}))
	t.Cleanup(feedServer.Close)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: feedServer.URL + "/feed.xml"})
	if err != nil {
		t.Fatal(err)
	}

	refreshed.Store(true)
	if err := regularUserClient.RefreshFeed(feedID); err != nil {
		t.Fatal(err)
	}

	result, err := regularUserClient.FeedEntries(feedID, nil)
	if err != nil {
		t.Fatal(err)
	}

	entriesByTitle := make(map[string]*miniflux.Entry, len(result.Entries))
	for _, entry := range result.Entries {
		entriesByTitle[entry.Title] = entry
	}

	// Entries are stored in the order of the feed document from the bottom up,
	// so their creation and change dates must increase in that order.
	titles := []string{"Entry 1", "Entry 2", "Entry 3", "Entry 4", "Entry 5"}
	for i, title := range titles {
		entry, ok := entriesByTitle[title]
		if !ok {
			t.Fatalf(`Missing entry %q, got %d entries`, title, len(result.Entries))
		}
		if i == 0 {
			continue
		}
		previous := entriesByTitle[titles[i-1]]
		if !entry.CreatedAt.After(previous.CreatedAt) {
			t.Errorf(`Expected %q to be created after %q, got %v and %v`, title, previous.Title, entry.CreatedAt, previous.CreatedAt)
		}
		if !entry.ChangedAt.After(previous.ChangedAt) {
			t.Errorf(`Expected %q to be changed after %q, got %v and %v`, title, previous.Title, entry.ChangedAt, previous.ChangedAt)
		}
	}

	if year := entriesByTitle["Entry 1"].Date.UTC().Year(); year != 0 {
		t.Errorf(`Expected the date of "Entry 1" to be in year 0, got %v`, entriesByTitle["Entry 1"].Date)
	}
}

func TestRefreshFeedUpdatesEntriesAndEnclosures(t *testing.T) {
	t.Parallel()

	const initialFeedContent = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
	<channel>
		<title>Refreshed Feed</title>
		<link>https://example.org/</link>
		<item>
			<title>Episode B</title>
			<guid>episode-b</guid>
			<link>https://example.org/episode-b</link>
			<enclosure url="https://example.org/episode-b.mp3" length="2" type="audio/mpeg"/>
		</item>
		<item>
			<title>Episode A</title>
			<guid>episode-a</guid>
			<link>https://example.org/episode-a</link>
			<enclosure url="https://example.org/episode-a-1.mp3" length="1" type="audio/mpeg"/>
			<enclosure url="https://example.org/episode-a-2.mp3" length="1" type="audio/mpeg"/>
		</item>
	</channel>
</rss>`

	// Episode A changes its title, tags and enclosures, Episode B loses its
	// enclosure, Episode C is new, and Episode D is new and listed twice.
	const refreshedFeedContent = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
	<channel>
		<title>Refreshed Feed</title>
		<link>https://example.org/</link>
		<item>
			<title>Episode D</title>
			<link>https://example.org/episode-d</link>
		</item>
		<item>
			<title>Episode C</title>
			<guid>episode-c</guid>
			<link>https://example.org/episode-c</link>
			<enclosure url="https://example.org/episode-c.mp3" length="3" type="audio/mpeg"/>
		</item>
		<item>
			<title>Episode B</title>
			<guid>episode-b</guid>
			<link>https://example.org/episode-b</link>
		</item>
		<item>
			<title>Episode A (updated)</title>
			<guid>episode-a</guid>
			<link>https://example.org/episode-a</link>
			<category>news</category>
			<enclosure url="https://example.org/episode-a-1.mp3" length="1" type="audio/mpeg"/>
			<enclosure url="https://example.org/episode-a-3.mp3" length="1" type="audio/mpeg"/>
		</item>
		<item>
			<title>Episode D (again)</title>
			<link>https://example.org/episode-d</link>
		</item>
	</channel>
</rss>`

	var feedContent atomic.Value
	feedContent.Store(initialFeedContent)

	feedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		io.WriteString(w, feedContent.Load().(string))
	}))
	t.Cleanup(feedServer.Close)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: feedServer.URL + "/feed.xml"})
	if err != nil {
		t.Fatal(err)
	}

	entriesByURL := func() map[string]*miniflux.Entry {
		t.Helper()
		result, err := regularUserClient.FeedEntries(feedID, nil)
		if err != nil {
			t.Fatal(err)
		}
		entries := make(map[string]*miniflux.Entry, len(result.Entries))
		for _, entry := range result.Entries {
			entries[entry.URL] = entry
		}
		return entries
	}

	enclosureURLs := func(entry *miniflux.Entry) []string {
		var urls []string
		for _, enclosure := range entry.Enclosures {
			urls = append(urls, enclosure.URL)
		}
		slices.Sort(urls)
		return urls
	}

	before := entriesByURL()
	if len(before) != 2 {
		t.Fatalf(`Expected 2 entries before the refresh, got %d`, len(before))
	}
	entryA := before["https://example.org/episode-a"]
	var enclosureA1ID int64
	for _, enclosure := range entryA.Enclosures {
		if enclosure.URL == "https://example.org/episode-a-1.mp3" {
			enclosureA1ID = enclosure.ID
		}
	}

	feedContent.Store(refreshedFeedContent)
	if err := regularUserClient.RefreshFeed(feedID); err != nil {
		t.Fatal(err)
	}

	after := entriesByURL()
	if len(after) != 4 {
		t.Fatalf(`Expected 4 entries after the refresh, got %d`, len(after))
	}

	updatedA := after["https://example.org/episode-a"]
	if updatedA.ID != entryA.ID {
		t.Errorf(`Expected Episode A to keep ID %d, got %d`, entryA.ID, updatedA.ID)
	}
	if updatedA.Title != "Episode A (updated)" {
		t.Errorf(`Unexpected title for Episode A: %q`, updatedA.Title)
	}
	if len(updatedA.Tags) != 1 || updatedA.Tags[0] != "news" {
		t.Errorf(`Unexpected tags for Episode A: %v`, updatedA.Tags)
	}
	if urls := enclosureURLs(updatedA); !slices.Equal(urls, []string{"https://example.org/episode-a-1.mp3", "https://example.org/episode-a-3.mp3"}) {
		t.Errorf(`Unexpected enclosures for Episode A: %v`, urls)
	}
	for _, enclosure := range updatedA.Enclosures {
		if enclosure.URL == "https://example.org/episode-a-1.mp3" && enclosure.ID != enclosureA1ID {
			t.Errorf(`Expected the kept enclosure to keep ID %d, got %d`, enclosureA1ID, enclosure.ID)
		}
	}

	if urls := enclosureURLs(after["https://example.org/episode-b"]); len(urls) != 0 {
		t.Errorf(`Expected Episode B to have no enclosures, got %v`, urls)
	}

	if urls := enclosureURLs(after["https://example.org/episode-c"]); !slices.Equal(urls, []string{"https://example.org/episode-c.mp3"}) {
		t.Errorf(`Unexpected enclosures for Episode C: %v`, urls)
	}

	if after["https://example.org/episode-d"] == nil {
		t.Error(`Expected Episode D to be created`)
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
