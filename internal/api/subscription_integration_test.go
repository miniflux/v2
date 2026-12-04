// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestDiscoverSubscriptionsEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	client := newAdminClient(t)
	subscriptions, err := client.Discover(fixture.WebsiteURL)
	if err != nil {
		t.Fatal(err)
	}

	if len(subscriptions) == 0 {
		t.Fatal(`Expected subscriptions, got none`)
	}

	if subscriptions[0].Title != servertest.SubscriptionTitle {
		t.Errorf(`Unexpected subscription title: got %q, want %q`, subscriptions[0].Title, servertest.SubscriptionTitle)
	}

	if subscriptions[0].URL != fixture.FeedURL {
		t.Errorf(`Unexpected subscription URL: got %q, want %q`, subscriptions[0].URL, fixture.FeedURL)
	}
}

func TestDiscoverSubscriptionsWithInvalidURL(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.Discover("invalid_url")
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Discovering an invalid URL: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestDiscoverSubscriptionsWithNoSubscription(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	if _, err := client.Discover(servertest.Require(t).URL); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Discovering a website without feeds: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}
