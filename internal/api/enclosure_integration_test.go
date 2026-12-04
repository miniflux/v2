// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestUpdateEnclosureEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entries := servertest.FeedEntries(t, regularUserClient, feedID)
	if len(entries[1].Enclosures) == 0 {
		t.Fatal(`Expected an enclosure in the second fixture entry, got none`)
	}
	enclosure := entries[1].Enclosures[0]

	err := regularUserClient.UpdateEnclosure(enclosure.ID, &miniflux.EnclosureUpdateRequest{
		MediaProgression: 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	updatedEnclosure, err := regularUserClient.Enclosure(enclosure.ID)
	if err != nil {
		t.Fatal(err)
	}

	if updatedEnclosure.MediaProgression != 20 {
		t.Errorf(`Unexpected media progression: got %d, want %d`, updatedEnclosure.MediaProgression, 20)
	}
}

func TestGetEnclosureEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entries := servertest.FeedEntries(t, regularUserClient, feedID)
	if len(entries[1].Enclosures) == 0 {
		t.Fatal(`Expected an enclosure in the second fixture entry, got none`)
	}
	expectedEnclosure := entries[1].Enclosures[0]

	enclosure, err := regularUserClient.Enclosure(expectedEnclosure.ID)
	if err != nil {
		t.Fatal(err)
	}

	if enclosure.ID != expectedEnclosure.ID {
		t.Errorf(`Unexpected enclosure ID: got %d, want %d`, enclosure.ID, expectedEnclosure.ID)
	}

	if _, err = regularUserClient.Enclosure(nonexistentID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching a nonexistent enclosure: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}
