// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestRefreshFeedEntriesSkipsUnchangedEntries(t *testing.T) {
	db := openTestDatabase(t)
	store := NewStorage(db)
	userID, feedID := createTestFeed(t, db)

	if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{newRefreshTestEntry("original")}, true); err != nil {
		t.Fatal(err)
	}

	// PostgreSQL gives a row a new xmin each time it writes a new version of it.
	var originalRowVersion, rowVersion string
	if err := db.QueryRow(`SELECT xmin::text FROM entries WHERE feed_id=$1`, feedID).Scan(&originalRowVersion); err != nil {
		t.Fatal(err)
	}

	if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{newRefreshTestEntry("original")}, true); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT xmin::text FROM entries WHERE feed_id=$1`, feedID).Scan(&rowVersion); err != nil {
		t.Fatal(err)
	}
	if rowVersion != originalRowVersion {
		t.Errorf(`Expected the unchanged entry to keep row version %s, got %s`, originalRowVersion, rowVersion)
	}

	if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{newRefreshTestEntry("updated")}, true); err != nil {
		t.Fatal(err)
	}
	var content string
	if err := db.QueryRow(`SELECT content FROM entries WHERE feed_id=$1`, feedID).Scan(&content); err != nil {
		t.Fatal(err)
	}
	if content != "updated" {
		t.Errorf(`Expected the changed entry to have content "updated", got %q`, content)
	}
}

func TestRefreshFeedEntriesUpdatesEnclosuresOfUnchangedEntries(t *testing.T) {
	db := openTestDatabase(t)
	store := NewStorage(db)
	userID, feedID := createTestFeed(t, db)

	entry := newRefreshTestEntry("content")
	entry.Enclosures = model.EnclosureList{{URL: "https://example.org/episode.mp3", MimeType: "audio/mpeg"}}
	if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{entry}, true); err != nil {
		t.Fatal(err)
	}

	var enclosureCount int
	if err := db.QueryRow(`SELECT count(*) FROM enclosures WHERE user_id=$1`, userID).Scan(&enclosureCount); err != nil {
		t.Fatal(err)
	}
	if enclosureCount != 1 {
		t.Fatalf(`Expected 1 enclosure, got %d`, enclosureCount)
	}

	if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{newRefreshTestEntry("content")}, true); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM enclosures WHERE user_id=$1`, userID).Scan(&enclosureCount); err != nil {
		t.Fatal(err)
	}
	if enclosureCount != 0 {
		t.Errorf(`Expected the removed enclosure to be deleted, got %d enclosures`, enclosureCount)
	}
}

// newRefreshTestEntry returns an entry with the given content, as a feed refresh passes it to the storage.
func newRefreshTestEntry(content string) *model.Entry {
	return &model.Entry{
		Hash:    "refresh-test",
		Title:   "Title",
		URL:     "https://example.org/entry",
		Content: content,
		Tags:    []string{"tag"},
	}
}

func TestRefreshFeedEntriesContentURL(t *testing.T) {
	db := openTestDatabase(t)
	store := NewStorage(db)
	userID, feedID := createTestFeed(t, db)

	const first = "https://example.org/first"
	const second = "https://example.org/second"
	for _, tc := range []struct {
		src    string
		update bool
		want   string
	}{
		{first, true, first},
		{second, false, first},
		{second, true, second},
		{"", true, ""},
	} {
		entry := newRefreshTestEntry("Summary")
		entry.ContentURL = tc.src
		if _, err := store.RefreshFeedEntries(userID, feedID, model.Entries{entry}, tc.update); err != nil {
			t.Fatal(err)
		}
		got, err := store.NewEntryQueryBuilder(userID).WithFeedID(feedID).GetEntry()
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || got.ContentURL != tc.want || got.URL != entry.URL || got.Content != entry.Content {
			t.Fatalf("After refresh with src=%q and update=%t, expected content URL %q and unchanged URL and summary, got %+v", tc.src, tc.update, tc.want, got)
		}
	}
}
