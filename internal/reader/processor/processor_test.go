// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("Feed cookie sent to a different site")
		}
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
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/timeout":
			<-r.Context().Done()
		case "/original":
			t.Error("Unexpected fallback request to the entry link")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	feed := &model.Feed{
		FeedURL: "https://example.org/feed", Cookie: "session=private", ScraperRules: "article",
		UrlRewriteRules: `rewrite("/source$"|"/article")`,
	}
	entry := model.NewEntry()
	entry.URL = server.URL + "/original"
	entry.ContentURL = server.URL + "/source"
	if err := ProcessEntryWebPage(feed, entry, &model.User{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entry.Content, server.URL+"/docs/next") || strings.Contains(entry.Content, "script") {
		t.Fatalf("Expected sanitized content relative to the final URL, got %q", entry.Content)
	}
	if entry.URL != server.URL+"/original" || entry.ContentURL != server.URL+"/source" {
		t.Fatal("Rewriting the request changed the saved URLs")
	}

	for _, path := range []string{"missing", "pdf", "loop", "timeout"} {
		t.Run(path, func(t *testing.T) {
			entry.ContentURL = server.URL + "/" + path
			entry.Content = "Preview"
			if err := ProcessEntryWebPage(feed, entry, &model.User{}); err == nil || entry.Content != "Preview" {
				t.Fatalf("Expected a failed fetch to preserve the summary, got %q, error %v", entry.Content, err)
			}
		})
	}
}
