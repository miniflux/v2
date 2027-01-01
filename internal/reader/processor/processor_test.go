// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/model"
)

func TestProcessEntryWebPageContentURL(t *testing.T) {
	t.Setenv("FETCHER_ALLOW_PRIVATE_NETWORKS", "1")
	t.Setenv("HTTP_CLIENT_TIMEOUT", "1")
	opts, err := config.NewConfigParser().ParseEnvironmentVariables()
	if err != nil {
		t.Fatal(err)
	}
	previous := config.Opts
	config.Opts = opts
	t.Cleanup(func() { config.Opts = previous })

	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Count the redirect loop once, regardless of the client's redirect limit.
		if r.URL.RawQuery == "" {
			mu.Lock()
			requests = append(requests, r.URL.Path)
			mu.Unlock()
		}
		if r.Header.Get("Cookie") != "" {
			t.Error("Feed cookie sent to a different site")
		}
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/article":
			http.Redirect(w, r, "/docs/page", http.StatusFound)
		case "/docs/page":
			w.Header().Set("Content-Type", "application/xhtml+xml")
			fmt.Fprint(w, `<article><a href="next">Next</a><script>alert(1)</script></article>`)
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			fmt.Fprint(w, "PDF")
		case "/loop":
			http.Redirect(w, r, "/loop?redirect", http.StatusFound)
		case "/timeout":
			<-r.Context().Done()
		case "/empty":
			fmt.Fprint(w, "<p></p> <p>  </p>")
		case "/script":
			fmt.Fprint(w, "<p><script>alert(1)</script></p>")
		case "/original":
			fmt.Fprint(w, "<article><p>Original text</p></article>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	user := &model.User{ShowReadingTime: true, DefaultReadingSpeed: 200, CJKReadingSpeed: 400}
	for _, tc := range []struct {
		name, source, original, rules, wantContent string
		wantRequests                               []string
	}{
		{"source succeeds", "/source", "/original", "article", server.URL + "/docs/next", []string{"/article", "/docs/page"}},
		{"not found", "/missing", "/original", "article", "Original text", []string{"/missing", "/original"}},
		{"unsupported type", "/pdf", "/original", "article", "Original text", []string{"/pdf", "/original"}},
		{"redirect loop", "/loop", "/original", "article", "Original text", []string{"/loop", "/original"}},
		{"timeout", "/timeout", "/original", "article", "Original text", []string{"/timeout", "/original"}},
		{"no match", "/empty", "/original", "article", "Original text", []string{"/empty", "/original"}},
		{"empty readability result", "/empty", "/original", "", "Original text", []string{"/empty", "/original"}},
		{"empty after sanitizing", "/script", "/original", "p", "Original text", []string{"/script", "/original"}},
		{"both fail", "/missing", "/pdf", "article", "", []string{"/missing", "/pdf"}},
		{"empty fallback", "/script", "/empty", "p", "", []string{"/script", "/empty"}},
		{"regular URL only", "", "/original", "article", "Original text", []string{"/original"}},
		{"empty regular URL result", "", "/empty", "p", "", []string{"/empty"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := model.NewEntry()
			entry.Feed.FeedURL = "https://example.org/feed"
			entry.Feed.Cookie = "session=private"
			entry.Feed.ScraperRules = tc.rules
			entry.Feed.UrlRewriteRules = `rewrite("/source$"|"/article")`
			entry.Feed.RewriteRules = `replace_title("^"|"New ")`
			entry.URL = server.URL + tc.original
			if tc.source != "" {
				entry.ContentURL = server.URL + tc.source
			}
			entry.Title, entry.Content, entry.ReadingTime = "Story", "Preview", 5
			before := *entry
			err := ProcessEntryWebPage(entry.Feed, entry, user)

			mu.Lock()
			got := requests
			requests = nil
			mu.Unlock()
			if !slices.Equal(got, tc.wantRequests) {
				t.Errorf("Got requests %v, want %v", got, tc.wantRequests)
			}
			if entry.URL != before.URL || entry.ContentURL != before.ContentURL {
				t.Error("Fetching changed the saved URLs")
			}
			if tc.wantContent == "" {
				if err == nil || entry.Content != before.Content || entry.Title != before.Title || entry.ReadingTime != before.ReadingTime {
					t.Fatalf("Expected a failed fetch to preserve the entry, got %+v, error %v", entry, err)
				}
				return
			}
			if err != nil || !strings.Contains(entry.Content, tc.wantContent) || strings.Contains(entry.Content, "script") {
				t.Fatalf("Expected sanitized content containing %q, got %q, error %v", tc.wantContent, entry.Content, err)
			}
			if entry.Title != "New Story" || entry.ReadingTime != 1 {
				t.Errorf("Unexpected title %q or reading time %d", entry.Title, entry.ReadingTime)
			}
		})
	}
}

func TestIsEmptyContent(t *testing.T) {
	for _, tc := range []struct {
		content string
		empty   bool
	}{
		{"", true},
		{" \n\t", true},
		{"<p></p>", true},
		{" <p> \n </p>\t<p></p> ", true},
		{"<div><div><p> </p></div></div>", true},
		{"Text", false},
		{"<p></p><p>Text</p>", false},
		{`<p><img src="photo.jpg"></p>`, false},
	} {
		if got := isEmptyContent(tc.content); got != tc.empty {
			t.Errorf("isEmptyContent(%q) = %v, want %v", tc.content, got, tc.empty)
		}
	}
}
