// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"testing"
	"time"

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

func TestCleanOldEntryTombstones(t *testing.T) {
	db := openTestDatabase(t)
	store := NewStorage(db)
	_, feedID := createTestFeed(t, db)
	_, otherFeedID := createTestFeed(t, db)

	_, err := db.Exec(`
		INSERT INTO entry_tombstones (feed_id, hash, deleted_at) VALUES
			($1, 'first', now() - interval '40 days'),
			($1, 'second', now() - interval '31 days'),
			($2, 'first', now() - interval '29 days')
	`, feedID, otherFeedID)
	if err != nil {
		t.Fatal(err)
	}

	if count, err := store.CleanOldEntryTombstones(0, 1); err != nil || count != 0 {
		t.Fatalf("Expected disabled cleanup to remove nothing, got %d, err=%v", count, err)
	}

	const retention = 30 * 24 * time.Hour
	if count, err := store.CleanOldEntryTombstones(retention, 1); err != nil || count != 1 {
		t.Fatalf("Expected one tombstone to be removed, got %d, err=%v", count, err)
	}
	if !store.IsNewEntry(feedID, "first") || store.IsNewEntry(feedID, "second") {
		t.Fatal("Expected only the oldest entry to be eligible for import again")
	}

	if count, err := store.CleanOldEntryTombstones(retention, 10); err != nil || count != 1 {
		t.Fatalf("Expected one remaining expired tombstone, got %d, err=%v", count, err)
	}
	if !store.IsNewEntry(feedID, "second") || store.IsNewEntry(otherFeedID, "first") {
		t.Fatal("Expected the recent tombstone in the other feed to be preserved")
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
