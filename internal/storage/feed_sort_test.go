// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage // import "miniflux.app/v2/internal/storage"

import (
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestSortFeeds(t *testing.T) {
	newFeeds := func() model.Feeds {
		return model.Feeds{
			{ID: 1, Title: "Bravo", UnreadCount: 1},
			{ID: 2, Title: "alpha", UnreadCount: 3},
			{ID: 3, Title: "Charlie", UnreadCount: 0, ParsingErrorCount: 2},
			{ID: 4, Title: "Delta", UnreadCount: 10, Disabled: true},
		}
	}

	t.Run("default order", func(t *testing.T) {
		feeds := newFeeds()
		sortFeeds(feeds, "unread_count")

		expected := []string{"Charlie", "alpha", "Bravo", "Delta"}
		for i, title := range expected {
			if feeds[i].Title != title {
				t.Fatalf("unexpected feed at index %d: got %q, want %q", i, feeds[i].Title, title)
			}
		}
	})

	t.Run("alphabetical order", func(t *testing.T) {
		feeds := newFeeds()
		sortFeeds(feeds, "alphabetical")

		expected := []string{"alpha", "Bravo", "Charlie", "Delta"}
		for i, title := range expected {
			if feeds[i].Title != title {
				t.Fatalf("unexpected feed at index %d: got %q, want %q", i, feeds[i].Title, title)
			}
		}
	})
}
