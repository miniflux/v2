// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestCreateFeedSendsAcceptLanguage(t *testing.T) {
	t.Parallel()

	for _, scenario := range []struct{ name, preference string }{
		{"configured", "it-IT,it;q=0.9,en;q=0.8"},
		{"blank", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			observed := make(chan http.Header, 1)
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/feed" {
					http.NotFound(w, r)
					return
				}
				observed <- r.Header
				w.Header().Set("Content-Type", "application/rss+xml")
				fmt.Fprintf(w, `<rss version="2.0"><channel><title>Test</title><link>http://%s/</link></channel></rss>`, r.Host)
			}))
			t.Cleanup(site.Close)

			client, _ := newRegularUser(t)
			feedID, err := client.CreateFeed(&miniflux.FeedCreationRequest{
				FeedURL: site.URL + "/feed", UserAgent: "TestAgent/1.0", AcceptLanguage: scenario.preference,
			})
			if err != nil {
				t.Fatal(err)
			}
			headers := checkAcceptLanguage(t, observed, scenario.preference)
			if got := headers.Get("User-Agent"); got != "TestAgent/1.0" {
				t.Errorf("User-Agent = %q, want TestAgent/1.0", got)
			}
			feed, err := client.Feed(feedID)
			if err != nil {
				t.Fatal(err)
			}
			if feed.AcceptLanguage != scenario.preference {
				t.Errorf("Stored accept_language = %q, want %q", feed.AcceptLanguage, scenario.preference)
			}
		})
	}
}

func TestFeedRefreshUsesUpdatedAcceptLanguage(t *testing.T) {
	t.Parallel()

	observed := make(chan http.Header, 4)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed" {
			http.NotFound(w, r)
			return
		}
		observed <- r.Header
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("ETag", `"same-tag"`)
		w.Header().Set("Last-Modified", "Wed, 01 Jan 2025 00:00:00 GMT")
		fmt.Fprintf(w, `<rss version="2.0"><channel><title>Test</title><link>http://%s/</link></channel></rss>`, r.Host)
	}))
	t.Cleanup(site.Close)

	client, _ := newRegularUser(t)
	feedID, err := client.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: site.URL + "/feed", AcceptLanguage: "en"})
	if err != nil {
		t.Fatal(err)
	}
	checkAcceptLanguage(t, observed, "en")

	for _, preference := range []string{"it-IT", ""} {
		if _, err := client.UpdateFeed(feedID, &miniflux.FeedModificationRequest{AcceptLanguage: new(preference)}); err != nil {
			t.Fatal(err)
		}
		if err := client.RefreshFeed(feedID); err != nil {
			t.Fatal(err)
		}
		headers := checkAcceptLanguage(t, observed, preference)
		if headers.Get("If-None-Match") != "" || headers.Get("If-Modified-Since") != "" {
			t.Error("Refresh sent cache validators from the previous language preference")
		}
	}
}

func TestArticleDownloadsScopeAcceptLanguage(t *testing.T) {
	t.Parallel()

	const preference = "it-IT,it;q=0.9"
	for _, scenario := range []struct {
		name                               string
		differentSiteURL, differentArticle bool
		want                               string
	}{
		{"feed site", false, false, preference},
		{"publisher site", true, true, preference},
		{"unrelated site", false, true, ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			testArticleDownloadAcceptLanguage(t, preference, scenario.want, scenario.differentSiteURL, scenario.differentArticle)
		})
	}
}

func testArticleDownloadAcceptLanguage(t *testing.T, preference, want string, differentSiteURL, differentArticle bool) {
	t.Helper()

	observed := make(chan http.Header, 4)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			siteHost, articleHost := r.Host, r.Host
			// Use a second host without relying on DNS outside the test machine.
			if differentSiteURL {
				siteHost = strings.Replace(r.Host, "127.0.0.1", "localhost", 1)
			}
			if differentArticle {
				articleHost = strings.Replace(r.Host, "127.0.0.1", "localhost", 1)
			}
			w.Header().Set("Content-Type", "application/rss+xml")
			fmt.Fprintf(w, `<rss version="2.0"><channel><title>Test</title><link>http://%s/</link><item><guid>article</guid><title>Test article</title><link>http://%s/article</link><description>Summary</description></item></channel></rss>`, siteHost, articleHost)
		case "/article":
			observed <- r.Header
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<html><head><title>Test article</title></head><body><article><p>Full text</p></article></body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)

	client, _ := newRegularUser(t)
	feedID, err := client.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL: site.URL + "/feed", AcceptLanguage: preference, Crawler: true, ScraperRules: "article",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("automatic", func(t *testing.T) {
		checkAcceptLanguage(t, observed, want)
	})
	t.Run("manual", func(t *testing.T) {
		result, err := client.FeedEntries(feedID, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Entries) != 1 {
			t.Fatalf("Got %d entries, want 1", len(result.Entries))
		}
		if _, err := client.FetchEntryOriginalContent(result.Entries[0].ID); err != nil {
			t.Fatal(err)
		}
		checkAcceptLanguage(t, observed, want)
	})
}

func TestDiscoverSendsAcceptLanguage(t *testing.T) {
	t.Parallel()

	observed := make(chan http.Header, 1)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed <- r.Header
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><link rel="alternate" type="application/rss+xml" href="/feed"></head></html>`)
	}))
	t.Cleanup(site.Close)

	_, user := newRegularUser(t)
	status, body := sendFeedLanguageRequest(t, user.Username, http.MethodPost, "/v1/discover", fmt.Sprintf(`{"url":%q,"accept_language":"it-IT"}`, site.URL))
	if status != http.StatusOK {
		t.Fatalf("Discovering feeds: got status %d, want 200: %s", status, body)
	}
	checkAcceptLanguage(t, observed, "it-IT")
}

func TestAcceptLanguageRejectsControlCharacters(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)
	client, user := newRegularUser(t)
	feedID := fixture.Subscribe(t, client)

	for _, endpoint := range []struct{ method, path, bodyURL string }{
		{http.MethodPost, "/v1/feeds", `"feed_url":` + fmt.Sprintf("%q", fixture.FeedURL+"?new")},
		{http.MethodPut, fmt.Sprintf("/v1/feeds/%d", feedID), `"title":"Test"`},
		{http.MethodPost, "/v1/discover", `"url":` + fmt.Sprintf("%q", fixture.WebsiteURL)},
	} {
		t.Run(endpoint.method+endpoint.path, func(t *testing.T) {
			for _, value := range []string{`"it-IT\r\nen"`, `"it-IT\u0000"`, `"it-IT\t"`, `"it-IT\u007f"`} {
				status, body := sendFeedLanguageRequest(t, user.Username, endpoint.method, endpoint.path, `{"accept_language":`+value+`,`+endpoint.bodyURL+`}`)
				if status != http.StatusBadRequest {
					t.Errorf("Accept-Language %s: got status %d, want 400: %s", value, status, body)
				}
			}
		})
	}
}

func checkAcceptLanguage(t *testing.T, observed <-chan http.Header, want string) http.Header {
	t.Helper()

	select {
	case headers := <-observed:
		if got := headers.Get("Accept-Language"); got != want {
			t.Errorf("Accept-Language = %q, want %q", got, want)
		}
		if want == "" && len(headers.Values("Accept-Language")) != 0 {
			t.Error("Accept-Language should be absent for a blank preference")
		}
		return headers
	default:
		t.Fatal("No download was observed")
		return nil
	}
}

func sendFeedLanguageRequest(t *testing.T, username, method, path, body string) (int, []byte) {
	t.Helper()

	request, err := http.NewRequest(method, servertest.Require(t).URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth(username, regularUserPassword)
	request.Header.Set("Content-Type", "application/json")
	return servertest.Send(t, request)
}
