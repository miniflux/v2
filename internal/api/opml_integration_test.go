// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestExportEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	fixture.Subscribe(t, regularUserClient)

	exportedData, err := regularUserClient.Export()
	if err != nil {
		t.Fatal(err)
	}

	if len(exportedData) == 0 {
		t.Error(`Expected exported data, got none`)
	}

	if !strings.HasPrefix(string(exportedData), "<?xml") {
		t.Errorf(`Unexpected OPML export: got %q, want an XML document`, string(exportedData))
	}
}

func TestImportEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	data := `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
	<body>
		<outline text="Test Category">
			<outline title="Test" text="Test" xmlUrl="` + fixture.FeedURL + `" htmlUrl="` + fixture.WebsiteURL + `"></outline>
		</outline>
	</body>
</opml>`

	if err := regularUserClient.Import(io.NopCloser(strings.NewReader(data))); err != nil {
		t.Fatal(err)
	}

	feeds, err := regularUserClient.Feeds()
	if err != nil {
		t.Fatal(err)
	}

	if len(feeds) != 1 {
		t.Fatalf(`Unexpected number of feeds: got %d, want 1`, len(feeds))
	}

	if feeds[0].FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, feeds[0].FeedURL, fixture.FeedURL)
	}

	if feeds[0].Category == nil || feeds[0].Category.Title != "Test Category" {
		t.Errorf(`Unexpected category of the imported feed: got %v, want %q`, feeds[0].Category, "Test Category")
	}
}

func TestImportEndpointSkipsInvalidFeeds(t *testing.T) {
	t.Parallel()

	regularUserClient, regularUser := newRegularUser(t)

	data := `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0" xmlns:miniflux="https://miniflux.app/opml">
	<body>
		<outline text="Valid Category">
			<outline title="Valid" xmlUrl="https://example.org/valid.xml"></outline>
			<outline title="Duplicate" xmlUrl="https://example.org/valid.xml"></outline>
		</outline>
		<outline text="Invalid Category">
			<outline title="Unsupported scheme" xmlUrl="feed://example.org/feed.xml"></outline>
			<outline title="Invalid rule" xmlUrl="https://example.org/invalid-rule.xml" miniflux:keeplistRules="["></outline>
		</outline>
	</body>
</opml>`

	request, err := http.NewRequest(http.MethodPost, servertest.Require(t).URL+"/v1/import", strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth(regularUser.Username, regularUserPassword)

	status, body := servertest.Send(t, request)
	if status != http.StatusCreated {
		t.Fatalf(`Unexpected status code: got %d, want %d: %s`, status, http.StatusCreated, body)
	}

	var result struct {
		Created  int `json:"created"`
		Existing int `json:"existing"`
		Skipped  []struct {
			FeedURL string `json:"feed_url"`
			Error   string `json:"error"`
		} `json:"skipped"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}

	if result.Created != 1 || result.Existing != 1 {
		t.Errorf(`Unexpected counts: got created=%d existing=%d, want created=1 existing=1`, result.Created, result.Existing)
	}

	if len(result.Skipped) != 2 {
		t.Fatalf(`Unexpected number of skipped feeds: got %d, want 2: %s`, len(result.Skipped), body)
	}

	for index, expectedFeedURL := range []string{"feed://example.org/feed.xml", "https://example.org/invalid-rule.xml"} {
		if result.Skipped[index].FeedURL != expectedFeedURL || result.Skipped[index].Error == "" {
			t.Errorf(`Unexpected skipped feed #%d: got %+v, want %q with an error`, index, result.Skipped[index], expectedFeedURL)
		}
	}

	categories, err := regularUserClient.Categories()
	if err != nil {
		t.Fatal(err)
	}

	categoryTitles := make([]string, 0, len(categories))
	for _, category := range categories {
		categoryTitles = append(categoryTitles, category.Title)
	}

	if !slices.Contains(categoryTitles, "Valid Category") {
		t.Errorf(`Expected the "Valid Category" category, got %v`, categoryTitles)
	}

	if slices.Contains(categoryTitles, "Invalid Category") {
		t.Errorf(`Expected no "Invalid Category" category, got %v`, categoryTitles)
	}
}

func TestImportEndpointRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	for _, test := range []struct {
		name string
		data string
	}{
		{"empty document", ""},
		{"not XML", "not xml"},
		{"RSS feed", `<rss version="2.0"><channel></channel></rss>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := regularUserClient.Import(io.NopCloser(strings.NewReader(test.data)))
			if !errors.Is(err, miniflux.ErrBadRequest) {
				t.Errorf(`Importing the document: got error %v, want %v`, err, miniflux.ErrBadRequest)
			}
		})
	}
}
