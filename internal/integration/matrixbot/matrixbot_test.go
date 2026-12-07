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
