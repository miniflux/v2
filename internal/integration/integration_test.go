// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/model"
)

func TestSendEntryLogsLinkwardenCollectionID(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, nil)
	logger := slog.New(handler)
	prev := slog.Default()
	slog.SetDefault(logger)
	defer slog.SetDefault(prev)

	entry := &model.Entry{ID: 52, URL: "https://example.org/test.html", Title: "Test"}
	coll := int64(12345)
	userIntegrations := &model.Integration{
		UserID:                 1,
		LinkwardenEnabled:      true,
		LinkwardenCollectionID: &coll,
		LinkwardenURL:          "",
		LinkwardenAPIKey:       "",
	}

	SendEntry(entry, userIntegrations)

	out := buf.String()
	if !strings.Contains(out, `"collection_id":12345`) {
		t.Fatalf("expected collection_id in logs; got: %s", out)
	}
}

func TestSendEntryLogsLinkwardenWithoutCollectionID(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, nil)
	logger := slog.New(handler)
	prev := slog.Default()
	slog.SetDefault(logger)
	defer slog.SetDefault(prev)

	entry := &model.Entry{ID: 52, URL: "https://example.org/test.html", Title: "Test"}
	userIntegrations := &model.Integration{
		UserID:            1,
		LinkwardenEnabled: true,
		LinkwardenURL:     "",
		LinkwardenAPIKey:  "",
	}

	SendEntry(entry, userIntegrations)

	out := buf.String()
	if strings.Contains(out, "collection_id") {
		t.Fatalf("did not expect collection_id in logs; got: %s", out)
	}
}

func TestSendEntryDoesNotLogWebhookURL(t *testing.T) {
	configureIntegrationAllowPrivateNetworksOption(t)
	logs := captureDebugLogs(t)
	webhookURL := newFailingWebhookURL(t)

	entry := &model.Entry{
		ID:    52,
		URL:   "https://example.org/test.html",
		Title: "Test",
		Feed:  &model.Feed{ID: 1, Category: &model.Category{ID: 1}},
	}
	userIntegrations := &model.Integration{UserID: 1, WebhookEnabled: true, WebhookURL: webhookURL}

	SendEntry(entry, userIntegrations)

	assertLogsDoNotContainWebhookURL(t, logs, "Unable to send entry to Webhook")
}

func TestPushEntriesDoesNotLogWebhookURL(t *testing.T) {
	configureIntegrationAllowPrivateNetworksOption(t)
	logs := captureDebugLogs(t)
	webhookURL := newFailingWebhookURL(t)

	feed := &model.Feed{ID: 1, Category: &model.Category{ID: 1}, WebhookURL: webhookURL}
	entries := model.Entries{&model.Entry{ID: 52, URL: "https://example.org/test.html", Title: "Test"}}
	userIntegrations := &model.Integration{UserID: 1, WebhookEnabled: true}

	PushEntries(feed, entries, userIntegrations)

	assertLogsDoNotContainWebhookURL(t, logs, "Unable to send new entries to Webhook")
}

func TestPushEntriesRoutesGotifyPerFeed(t *testing.T) {
	configureIntegrationAllowPrivateNetworksOption(t)

	tokens := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens <- r.Header.Get("X-Gotify-Key")
		w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(server.Close)

	entries := model.Entries{&model.Entry{Title: "Example", URL: "https://example.org/post"}}
	for _, tt := range []struct {
		name         string
		enabled      bool
		feed         model.Feed
		defaultToken string
		want         string
	}{
		{name: "account default", enabled: true, feed: model.Feed{GotifyEnabled: true}, defaultToken: "default", want: "default"},
		{name: "feed override", enabled: true, feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}, defaultToken: "default", want: "feed"},
		{name: "feed token without an account default", enabled: true, feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}, want: "feed"},
		{name: "no token configured", enabled: true, feed: model.Feed{GotifyEnabled: true}},
		{name: "feed off with account fallback", enabled: true, defaultToken: "default"},
		{name: "feed off with an override", enabled: true, feed: model.Feed{GotifyToken: "feed"}, defaultToken: "default"},
		{name: "integration disabled", feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			PushEntries(&tt.feed, entries, &model.Integration{
				GotifyEnabled: tt.enabled, GotifyURL: server.URL, GotifyToken: tt.defaultToken,
			})
			select {
			case sent := <-tokens:
				if tt.want == "" || sent != tt.want {
					t.Fatalf("unexpected Gotify request: token = %q, want %q", sent, tt.want)
				}
			default:
				if tt.want != "" {
					t.Fatalf("no Gotify request sent with token %q", tt.want)
				}
			}
			if len(tokens) != 0 {
				t.Fatal("sent more than one message")
			}
		})
	}
}

// newFailingWebhookURL returns a webhook URL with secrets in its userinfo, path and query, served by a failing server.
func newFailingWebhookURL(t *testing.T) string {
	t.Helper()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	server.Start()

	return strings.Replace(server.URL, "://", "://user:secret-password@", 1) + "/api/webhook/secret-id?token=secret-token"
}

func assertLogsDoNotContainWebhookURL(t *testing.T, logs *bytes.Buffer, expectedMessage string) {
	t.Helper()

	if !strings.Contains(logs.String(), expectedMessage) {
		t.Fatalf("expected %q in logs; got: %s", expectedMessage, logs.String())
	}

	for _, secret := range []string{"secret-password", "secret-id", "secret-token"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("expected logs to not contain %q; got: %s", secret, logs.String())
		}
	}
}

func captureDebugLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	return &logs
}

func configureIntegrationAllowPrivateNetworksOption(t *testing.T) {
	t.Helper()

	t.Setenv("INTEGRATION_ALLOW_PRIVATE_NETWORKS", "1")

	parsedOptions, err := config.NewConfigParser().ParseEnvironmentVariables()
	if err != nil {
		t.Fatalf("Unable to configure test options: %v", err)
	}

	previousOptions := config.Opts
	config.Opts = parsedOptions
	t.Cleanup(func() {
		config.Opts = previousOptions
	})
}
