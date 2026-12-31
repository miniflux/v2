// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"miniflux.app/v2/internal/http/server/servertest"
	"miniflux.app/v2/internal/model"
)

// Exercise the web edit handler using the same in-process server as the API tests.
func TestWebFeedUpdateAfterRedirect(t *testing.T) {
	t.Parallel()

	server := servertest.Require(t)
	restClient, user := newRegularUser(t)

	// Seed an authenticated session; the login flow is unrelated to feed editing.
	loggedUser, err := server.Store.UserByID(user.ID)
	if err != nil || loggedUser == nil {
		t.Fatalf("Could not load fixture user: %v", err)
	}
	session, secret := model.NewWebSession("test", "127.0.0.1")
	if err := server.Store.CreateWebSession(session); err != nil {
		t.Fatal(err)
	}
	session.SetUser(loggedUser)
	if err := server.Store.UpdateWebSession(session); err != nil {
		t.Fatal(err)
	}

	webClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, tc := range []struct {
		name            string
		redirectToOther bool
		fetchStatus     int
		wantStatus      int
	}{
		{"own redirected URL and concurrent metadata edit", false, http.StatusFound, http.StatusFound},
		{"redirect to another feed", true, http.StatusFound, http.StatusOK},
		{"temporary fetch failure", false, http.StatusServiceUnavailable, http.StatusFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := servertest.NewFeedFixture(t)
			feedID := fixture.Subscribe(t, restClient)
			feed, err := server.Store.FeedByID(user.ID, feedID)
			if err != nil || feed == nil {
				t.Fatalf("Could not load fixture feed: %v", err)
			}

			redirectURL := fixture.FeedURL
			if tc.redirectToOther {
				other := servertest.NewFeedFixture(t)
				other.Subscribe(t, restClient)
				redirectURL = other.FeedURL
			}

			const newETag = "etag-updated-during-resolution"
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Simulate a refresh while the edit handler is resolving the URL.
				updated := *feed
				updated.EtagHeader = newETag
				if err := server.Store.UpdateFeed(&updated); err != nil {
					t.Errorf("Concurrent feed update: %v", err)
					http.Error(w, "Fixture error", http.StatusInternalServerError)
					return
				}
				if tc.fetchStatus == http.StatusFound {
					http.Redirect(w, r, redirectURL, http.StatusFound)
					return
				}
				http.Error(w, http.StatusText(tc.fetchStatus), tc.fetchStatus)
			}))
			defer source.Close()

			updatePath := fmt.Sprintf("/feed/%d/update", feedID)
			values := url.Values{
				"csrf":        {session.CSRF()},
				"feed_url":    {source.URL},
				"site_url":    {fixture.WebsiteURL},
				"title":       {feed.Title},
				"category_id": {strconv.FormatInt(feed.Category.ID, 10)},
			}
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+updatePath, strings.NewReader(values.Encode()))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.AddCookie(&http.Cookie{Name: "MinifluxSessionID", Value: session.ID + "." + secret})
			response, err := webClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tc.wantStatus {
				t.Fatalf("Unexpected edit status: got %d, want %d", response.StatusCode, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK && !strings.Contains(string(body), "This feed already exists.") {
				t.Error("Expected duplicate feed error in the edit form")
			}
			if tc.wantStatus == http.StatusFound && response.Header.Get("Location") != fmt.Sprintf("/feed/%d/entries", feedID) {
				t.Errorf("Unexpected redirect: %q", response.Header.Get("Location"))
			}

			storedFeed, err := server.Store.FeedByID(user.ID, feedID)
			if err != nil || storedFeed == nil {
				t.Fatalf("Could not reload fixture feed: %v", err)
			}
			wantURL := source.URL
			if tc.redirectToOther {
				wantURL = fixture.FeedURL
			}
			if storedFeed.FeedURL != wantURL {
				t.Errorf("Unexpected stored URL: got %q, want %q", storedFeed.FeedURL, wantURL)
			}
			if storedFeed.EtagHeader != newETag {
				t.Errorf("Concurrent ETag change lost: got %q, want %q", storedFeed.EtagHeader, newETag)
			}
		})
	}
}
