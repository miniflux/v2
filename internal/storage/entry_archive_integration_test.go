// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"slices"
	"testing"
)

func newFeedLimitTestStorage(t *testing.T) *Storage {
	t.Helper()

	db := openTestDatabase(t)

	// Keep temporary tables on the same connection and leave the database unchanged.
	db.SetMaxOpenConns(1)
	_, err := db.Exec(`
		CREATE TEMP TABLE feeds (LIKE feeds INCLUDING DEFAULTS);
		CREATE TEMP TABLE entries (LIKE entries INCLUDING DEFAULTS);
		CREATE TEMP TABLE entry_tombstones (LIKE entry_tombstones INCLUDING ALL);

		INSERT INTO feeds (id, user_id, category_id, title, feed_url, site_url, max_entries) VALUES
			(21, 1, 1, 'Limited feed', 'https://example.org/21', 'https://example.org', 2),
			(22, 1, 1, 'Unlimited feed', 'https://example.org/22', 'https://example.org', 0),
			(23, 1, 1, 'Single entry feed', 'https://example.org/23', 'https://example.org', 1);
		INSERT INTO entries (id, user_id, feed_id, hash, title, url, status, starred, share_code, published_at, changed_at) VALUES
			(1, 1, 21, '1', 'Oldest', 'https://example.org/1', 'read', false, '', '2025-01-01', '2025-01-01'),
			(2, 1, 21, '2', 'Starred', 'https://example.org/2', 'read', true, '', '2025-01-02', '2025-01-02'),
			(3, 1, 21, '3', 'Shared', 'https://example.org/3', 'read', false, 'abc', '2025-01-03', '2025-01-03'),
			(4, 1, 21, '4', 'Recent', 'https://example.org/4', 'unread', false, '', '2025-01-04', '2025-01-04'),
			(5, 1, 21, '5', 'Newest', 'https://example.org/5', 'read', false, '', '2025-01-05', '2025-01-05'),
			(6, 1, 22, '6', 'Old', 'https://example.org/6', 'read', false, '', '2020-01-01', '2020-01-01'),
			(7, 1, 22, '7', 'Older', 'https://example.org/7', 'unread', false, '', '2019-01-01', '2019-01-01'),
			(8, 1, 23, '8', 'Replaced', 'https://example.org/8', 'read', false, '', '2024-12-31', '2024-12-31'),
			(9, 1, 23, '', 'Kept', 'https://example.org/9', 'unread', false, '', '2025-01-02', '2025-01-02'),
			(10, 1, 23, '10', 'Unread', 'https://example.org/10', 'unread', false, '', '2024-12-30', '2024-12-30');
	`)
	if err != nil {
		t.Fatal(err)
	}

	return NewStorage(db)
}

func remainingEntryIDs(t *testing.T, store *Storage) []int64 {
	t.Helper()

	rows, err := store.db.Query(`SELECT id FROM entries ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestArchiveEntriesAboveFeedLimit(t *testing.T) {
	store := newFeedLimitTestStorage(t)

	count, err := store.ArchiveEntriesAboveFeedLimit(100)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("Got %d archived entries, want 2", count)
	}

	if ids, want := remainingEntryIDs(t, store), []int64{2, 3, 4, 5, 6, 7, 9, 10}; !slices.Equal(ids, want) {
		t.Fatalf("Got remaining entries %v, want %v", ids, want)
	}

	var tombstones int
	if err := store.db.QueryRow(`
		SELECT count(*) FROM entry_tombstones
		WHERE (feed_id = 21 AND hash = '1') OR (feed_id = 23 AND hash = '8')
	`).Scan(&tombstones); err != nil {
		t.Fatal(err)
	}
	if tombstones != 2 {
		t.Fatalf("Got %d tombstones for the archived entries, want 2", tombstones)
	}

	if count, err := store.ArchiveEntriesAboveFeedLimit(100); err != nil || count != 0 {
		t.Fatalf("A second run archived %d entries (error %v), want 0", count, err)
	}
}

func TestArchiveEntriesAboveFeedLimitRespectsBatchSize(t *testing.T) {
	store := newFeedLimitTestStorage(t)

	count, err := store.ArchiveEntriesAboveFeedLimit(1)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("Got %d archived entries, want 1", count)
	}

	// The oldest entry above a limit goes first.
	if ids, want := remainingEntryIDs(t, store), []int64{1, 2, 3, 4, 5, 6, 7, 9, 10}; !slices.Equal(ids, want) {
		t.Fatalf("Got remaining entries %v, want %v", ids, want)
	}

	if count, err := store.ArchiveEntriesAboveFeedLimit(0); err != nil || count != 0 {
		t.Fatalf("A batch size of zero archived %d entries (error %v), want 0", count, err)
	}
}
