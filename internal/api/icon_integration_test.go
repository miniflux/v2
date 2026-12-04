// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestGetFeedIcon(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	icon, err := regularUserClient.FeedIcon(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if icon == nil {
		t.Fatal(`Expected an icon, got none`)
	}

	if icon.MimeType != "image/png" {
		t.Errorf(`Unexpected MIME type: got %q, want %q`, icon.MimeType, "image/png")
	}

	if len(icon.Data) == 0 {
		t.Error(`Expected icon data, got none`)
	}

	icon, err = regularUserClient.Icon(icon.ID)
	if err != nil {
		t.Fatal(err)
	}

	if icon == nil {
		t.Fatal(`Expected an icon, got none`)
	}

	if icon.MimeType != "image/png" {
		t.Errorf(`Unexpected MIME type: got %q, want %q`, icon.MimeType, "image/png")
	}

	if len(icon.Data) == 0 {
		t.Error(`Expected icon data, got none`)
	}
}

func TestGetFeedIconWithNonexistentFeedID(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.FeedIcon(nonexistentID)
	if !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching the icon of a nonexistent feed: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestGetIconWithNonexistentIconID(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.Icon(nonexistentID)
	if !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching a nonexistent icon: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestGetIconByIconIDFromAnotherUser(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	// The owner subscribes to a feed, which fetches and stores its icon.
	ownerClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, ownerClient)

	ownerIcon, err := ownerClient.FeedIcon(feedID)
	if err != nil {
		t.Fatal(err)
	}
	if ownerIcon == nil {
		t.Fatal(`Expected an icon, got none`)
	}

	// The owner can fetch its own icon by icon ID.
	if _, err := ownerClient.Icon(ownerIcon.ID); err != nil {
		t.Errorf(`Fetching the icon as its owner: got error %v, want nil`, err)
	}

	// Another user without access to that feed must not be able to fetch the icon.
	otherClient, _ := newRegularUser(t)

	if _, err := otherClient.Icon(ownerIcon.ID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching the icon as another user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}
