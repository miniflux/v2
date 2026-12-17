// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestWebFeedAcceptLanguage(t *testing.T) {
	t.Parallel()

	const preference = "it-IT,it;q=0.9"
	observed := make(chan http.Header, 4)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			observed <- r.Header
			w.Header().Set("Content-Type", "application/rss+xml")
			fmt.Fprintf(w, `<rss version="2.0"><channel><title>Test</title><link>http://%s/</link></channel></rss>`, r.Host)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)

	apiClient, user := newRegularUser(t)
	categories, err := apiClient.Categories()
	if err != nil || len(categories) == 0 {
		t.Fatalf("Getting categories: %v, got %d", err, len(categories))
	}
	baseURL := servertest.Require(t).URL
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	getPage := func(path string) *goquery.Document {
		t.Helper()
		response, err := browser.Get(baseURL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: got status %d", path, response.StatusCode)
		}
		page, err := goquery.NewDocumentFromReader(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	postForm := func(path string, page *goquery.Document, values url.Values) {
		t.Helper()
		csrf, ok := page.Find(`input[name="csrf"]`).First().Attr("value")
		if !ok || csrf == "" {
			t.Fatal("No CSRF token in page")
		}
		values.Set("csrf", csrf)
		response, err := browser.PostForm(baseURL+path, values)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("POST %s: got status %d", path, response.StatusCode)
		}
	}
	checkInput := func(page *goquery.Document, want string) {
		t.Helper()
		value, ok := page.Find(`input[type="text"][name="accept_language"]`).Attr("value")
		if !ok || value != want || page.Find(`label[for="form-accept-language"]`).Text() != "Accept-Language" {
			t.Errorf("Expected an Accept-Language input with value %q, got %q, present: %v", want, value, ok)
		}
	}

	postForm("/login", getPage("/"), url.Values{"username": {user.Username}, "password": {regularUserPassword}})
	addPage := getPage("/subscribe")
	checkInput(addPage, "")
	postForm("/subscribe", addPage, url.Values{
		"url": {site.URL + "/feed"}, "category_id": {strconv.FormatInt(categories[0].ID, 10)}, "accept_language": {preference},
	})
	checkAcceptLanguage(t, observed, preference)

	feeds, err := apiClient.Feeds()
	if err != nil || len(feeds) != 1 {
		t.Fatalf("Getting feeds: %v, got %d", err, len(feeds))
	}
	feed := feeds[0]
	editPage := getPage(fmt.Sprintf("/feed/%d/edit", feed.ID))
	checkInput(editPage, preference)
	postForm(fmt.Sprintf("/feed/%d/update", feed.ID), editPage, url.Values{
		"feed_url": {feed.FeedURL}, "site_url": {feed.SiteURL}, "title": {feed.Title},
		"category_id": {strconv.FormatInt(categories[0].ID, 10)}, "accept_language": {""},
	})
	if err := apiClient.RefreshFeed(feed.ID); err != nil {
		t.Fatal(err)
	}
	checkAcceptLanguage(t, observed, "")
}
