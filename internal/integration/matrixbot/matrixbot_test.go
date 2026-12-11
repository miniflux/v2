// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package matrixbot

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/model"
)

func TestPushEntriesLogsOutAfterSending(t *testing.T) {
	t.Setenv("INTEGRATION_ALLOW_PRIVATE_NETWORKS", "1")
	parsedOptions, err := config.NewConfigParser().ParseEnvironmentVariables()
	if err != nil {
		t.Fatal(err)
	}
	previousOptions := config.Opts
	config.Opts = parsedOptions
	t.Cleanup(func() { config.Opts = previousOptions })

	var calls []string
	var server *httptest.Server
	server = httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/.well-known/matrix/client":
			calls = append(calls, "discover")
			w.Write([]byte(`{"m.homeserver":{"base_url":"` + server.URL + `"}}`))
		case r.URL.Path == "/_matrix/client/v3/login":
			calls = append(calls, "login")
			w.Write([]byte(`{"access_token":"token-123","device_id":"DEVICE"}`))
		case strings.HasPrefix(r.URL.Path, "/_matrix/client/v3/rooms/"):
			calls = append(calls, "send")
			w.Write([]byte(`{"event_id":"$event"}`))
		case r.URL.Path == "/_matrix/client/v3/logout":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST for logout, got %s", r.Method)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer token-123" {
				t.Errorf("expected logout with the login access token, got %q", got)
			}
			calls = append(calls, "logout")
			w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	server.Start()

	feed := &model.Feed{Title: "Feed"}
	entries := model.Entries{{Title: "Entry", URL: "https://example.org/entry"}}
	if err := PushEntries(feed, entries, server.URL, "bot", "secret", "!room:example.org"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if want := []string{"discover", "login", "send", "logout"}; !slices.Equal(calls, want) {
		t.Fatalf("expected calls %v, got %v", want, calls)
	}
}

func TestFormatMessages(t *testing.T) {
	testCases := []struct {
		name              string
		feedTitle         string
		entries           model.Entries
		expectedText      string
		expectedFormatted string
	}{
		{
			name:              "plain text",
			feedTitle:         "Feed",
			entries:           model.Entries{{Title: "Entry", URL: "https://example.org/entry"}},
			expectedText:      "[Feed] Entry - https://example.org/entry",
			expectedFormatted: `<ul><li><strong>Feed</strong>: <a href="https://example.org/entry">Entry</a></li></ul>`,
		},
		{
			name:              "multiple entries",
			feedTitle:         "Feed",
			entries:           model.Entries{{Title: "First", URL: "https://example.org/1"}, {Title: "Second", URL: "https://example.org/2"}},
			expectedText:      "[Feed] First - https://example.org/1\n[Feed] Second - https://example.org/2",
			expectedFormatted: "<ul><li><strong>Feed</strong>: <a href=\"https://example.org/1\">First</a></li>\n<li><strong>Feed</strong>: <a href=\"https://example.org/2\">Second</a></li></ul>",
		},
		{
			name:              "entry title with special characters",
			feedTitle:         "Feed",
			entries:           model.Entries{{Title: `Q&A: why <div> is "bad" and 'slow'`, URL: "https://example.org/entry"}},
			expectedText:      `[Feed] Q&A: why <div> is "bad" and 'slow' - https://example.org/entry`,
			expectedFormatted: `<ul><li><strong>Feed</strong>: <a href="https://example.org/entry">Q&amp;A: why &lt;div&gt; is &#34;bad&#34; and &#39;slow&#39;</a></li></ul>`,
		},
		{
			name:              "feed title with markup",
			feedTitle:         "<b>Feed</b>",
			entries:           model.Entries{{Title: "Entry", URL: "https://example.org/entry"}},
			expectedText:      "[<b>Feed</b>] Entry - https://example.org/entry",
			expectedFormatted: `<ul><li><strong>&lt;b&gt;Feed&lt;/b&gt;</strong>: <a href="https://example.org/entry">Entry</a></li></ul>`,
		},
		{
			name:              "entry URL breaking out of the attribute",
			feedTitle:         "Feed",
			entries:           model.Entries{{Title: "Entry", URL: `https://example.org/a?x="><img src=x>`}},
			expectedText:      `[Feed] Entry - https://example.org/a?x="><img src=x>`,
			expectedFormatted: `<ul><li><strong>Feed</strong>: <a href="https://example.org/a?x=&#34;&gt;&lt;img src=x&gt;">Entry</a></li></ul>`,
		},
		{
			name:              "entry URL with query parameters",
			feedTitle:         "Feed",
			entries:           model.Entries{{Title: "Entry", URL: "https://example.org/?a=1&b=2"}},
			expectedText:      "[Feed] Entry - https://example.org/?a=1&b=2",
			expectedFormatted: `<ul><li><strong>Feed</strong>: <a href="https://example.org/?a=1&amp;b=2">Entry</a></li></ul>`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			feed := &model.Feed{Title: testCase.feedTitle}
			textMessage, formattedMessage := formatMessages(feed, testCase.entries)

			if textMessage != testCase.expectedText {
				t.Errorf("expected text message %q, got %q", testCase.expectedText, textMessage)
			}

			if formattedMessage != testCase.expectedFormatted {
				t.Errorf("expected formatted message %q, got %q", testCase.expectedFormatted, formattedMessage)
			}
		})
	}
}
