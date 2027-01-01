// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestGetAllFeedEntriesEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	results, err := regularUserClient.FeedEntries(feedID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(results.Entries) == 0 {
		t.Fatal(`Expected entries, got none`)
	}

	if results.Total == 0 {
		t.Errorf(`Unexpected total: got %d, want nonzero`, results.Total)
	}

	if results.Entries[0].FeedID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, results.Entries[0].FeedID, feedID)
	}

	if results.Entries[0].Feed.FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, results.Entries[0].Feed.FeedURL, fixture.FeedURL)
	}

	if results.Entries[0].Title == "" {
		t.Errorf(`Unexpected title: got %q, want nonempty`, results.Entries[0].Title)
	}
}

func TestGetAllCategoryEntriesEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	category, err := regularUserClient.CreateCategory("My category")
	if err != nil {
		t.Fatal(err)
	}

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:    fixture.FeedURL,
		CategoryID: category.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	results, err := regularUserClient.CategoryEntries(category.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(results.Entries) == 0 {
		t.Fatal(`Expected entries, got none`)
	}

	if results.Total == 0 {
		t.Errorf(`Unexpected total: got %d, want nonzero`, results.Total)
	}

	if results.Entries[0].FeedID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, results.Entries[0].FeedID, feedID)
	}

	if results.Entries[0].Feed.FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, results.Entries[0].Feed.FeedURL, fixture.FeedURL)
	}

	if results.Entries[0].Title == "" {
		t.Errorf(`Unexpected title: got %q, want nonempty`, results.Entries[0].Title)
	}
}

func TestGetAllEntriesEndpointWithFilter(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	feedEntries, err := regularUserClient.Entries(&miniflux.Filter{FeedID: feedID})
	if err != nil {
		t.Fatal(err)
	}

	if len(feedEntries.Entries) != servertest.EntryCount {
		t.Fatalf(`Unexpected number of entries: got %d, want %d`, len(feedEntries.Entries), servertest.EntryCount)
	}

	if feedEntries.Total != servertest.EntryCount {
		t.Errorf(`Unexpected total: got %d, want %d`, feedEntries.Total, servertest.EntryCount)
	}

	if feedEntries.Entries[0].FeedID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, feedEntries.Entries[0].FeedID, feedID)
	}

	if feedEntries.Entries[0].Feed.FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, feedEntries.Entries[0].Feed.FeedURL, fixture.FeedURL)
	}

	// Entries are sorted by ascending publication date by default.
	if feedEntries.Entries[0].Title != "Entry 1" {
		t.Errorf(`Unexpected title of the oldest entry: got %q, want %q`, feedEntries.Entries[0].Title, "Entry 1")
	}

	emptyPage, err := regularUserClient.Entries(&miniflux.Filter{
		FeedID: feedID,
		Limit:  1,
		Offset: feedEntries.Total,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(emptyPage.Entries) != 0 {
		t.Errorf(`Expected no entries beyond the final page, got %d`, len(emptyPage.Entries))
	}

	if emptyPage.Total != feedEntries.Total {
		t.Errorf(`Unexpected total beyond the final page: got %d, want %d`, emptyPage.Total, feedEntries.Total)
	}

	recentEntries, err := regularUserClient.Entries(&miniflux.Filter{Order: "published_at", Direction: "desc"})
	if err != nil {
		t.Fatal(err)
	}

	if len(recentEntries.Entries) != servertest.EntryCount {
		t.Fatalf(`Unexpected number of entries: got %d, want %d`, len(recentEntries.Entries), servertest.EntryCount)
	}

	if recentEntries.Entries[0].Title != "Entry 3" {
		t.Errorf(`Unexpected most recent entry: got %q, want %q`, recentEntries.Entries[0].Title, "Entry 3")
	}

	searchedEntries, err := regularUserClient.Entries(&miniflux.Filter{Search: servertest.SearchTerm})
	if err != nil {
		t.Fatal(err)
	}

	if searchedEntries.Total != 1 || len(searchedEntries.Entries) != 1 {
		t.Fatalf(`Unexpected search results: got %d entries and total %d, want 1 and 1`, len(searchedEntries.Entries), searchedEntries.Total)
	}

	if searchedEntries.Entries[0].Title != "Entry 2" {
		t.Errorf(`Unexpected search result: got %q, want %q`, searchedEntries.Entries[0].Title, "Entry 2")
	}

	if _, err := regularUserClient.Entries(&miniflux.Filter{Status: "invalid"}); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Listing entries with an invalid status: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}

	if _, err = regularUserClient.Entries(&miniflux.Filter{Direction: "invalid"}); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Listing entries with an invalid direction: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}

	if _, err = regularUserClient.Entries(&miniflux.Filter{Order: "invalid"}); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Listing entries with an invalid order: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestGetGlobalEntriesEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID, err := regularUserClient.CreateFeed(&miniflux.FeedCreationRequest{
		FeedURL:      fixture.FeedURL,
		HideGlobally: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	feed, err := regularUserClient.Feed(feedID)
	if err != nil {
		t.Fatal(err)
	}

	if !feed.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, feed.HideGlobally, true)
	}

	// Not filtering on GloballyVisible should return all entries.
	feedEntries, err := regularUserClient.Entries(&miniflux.Filter{FeedID: feedID})
	if err != nil {
		t.Fatal(err)
	}

	if len(feedEntries.Entries) == 0 {
		t.Error(`Expected entries of the hidden feed, got none`)
	}

	// The feed is hidden globally, so this should be empty.
	globallyVisibleEntries, err := regularUserClient.Entries(&miniflux.Filter{GloballyVisible: true})
	if err != nil {
		t.Fatal(err)
	}

	if len(globallyVisibleEntries.Entries) != 0 {
		t.Errorf(`Expected no globally visible entries, got %d`, len(globallyVisibleEntries.Entries))
	}
}

func TestGetEntryEndpoints(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entries := servertest.FeedEntries(t, regularUserClient, feedID)

	entry, err := regularUserClient.FeedEntry(feedID, entries[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.ID != entries[0].ID {
		t.Errorf(`Unexpected entry ID: got %d, want %d`, entry.ID, entries[0].ID)
	}

	if entry.FeedID != feedID {
		t.Errorf(`Unexpected feed ID: got %d, want %d`, entry.FeedID, feedID)
	}

	if entry.Feed.FeedURL != fixture.FeedURL {
		t.Errorf(`Unexpected feed URL: got %q, want %q`, entry.Feed.FeedURL, fixture.FeedURL)
	}

	entry, err = regularUserClient.Entry(entries[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.ID != entries[0].ID {
		t.Errorf(`Unexpected entry ID: got %d, want %d`, entry.ID, entries[0].ID)
	}

	entry, err = regularUserClient.CategoryEntry(entries[0].Feed.Category.ID, entries[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.ID != entries[0].ID {
		t.Errorf(`Unexpected entry ID: got %d, want %d`, entry.ID, entries[0].ID)
	}
}

func TestUpdateEntryStatusEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	if err := regularUserClient.UpdateEntries([]int64{entryID}, miniflux.EntryStatusRead); err != nil {
		t.Fatal(err)
	}

	entry, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Status != miniflux.EntryStatusRead {
		t.Errorf(`Unexpected status: got %q, want %q`, entry.Status, miniflux.EntryStatusRead)
	}
}

func TestUpdateEntriesStarredEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	// Star the entry without changing its status.
	if err := regularUserClient.UpdateEntriesStarred([]int64{entryID}, true); err != nil {
		t.Fatal(err)
	}

	entry, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if !entry.Starred {
		t.Errorf(`Unexpected starred flag: got %t, want %t`, entry.Starred, true)
	}

	if entry.Status != miniflux.EntryStatusUnread {
		t.Errorf(`Unexpected status: got %q, want %q`, entry.Status, miniflux.EntryStatusUnread)
	}

	// Unstar the entry.
	if err := regularUserClient.UpdateEntriesStarred([]int64{entryID}, false); err != nil {
		t.Fatal(err)
	}

	entry, err = regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Starred {
		t.Errorf(`Unexpected starred flag: got %t, want %t`, entry.Starred, false)
	}
}

func TestGetEntryIDsEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	// A new user should have no entries at all.
	result, err := regularUserClient.EntryIDs(nil)
	if err != nil {
		t.Fatal(err)
	}

	if result.EntryIDs == nil {
		t.Error(`Expected an empty list of entry IDs, got nil`)
	}

	if len(result.EntryIDs) != 0 {
		t.Errorf(`Expected no entry IDs for a new user, got %d`, len(result.EntryIDs))
	}

	if result.Total != 0 {
		t.Errorf(`Unexpected total for a new user: got %d, want 0`, result.Total)
	}

	// Subscribe to a feed so there are entries.
	feedID := fixture.Subscribe(t, regularUserClient)

	entries := servertest.FeedEntries(t, regularUserClient, feedID)

	// Without filters, all entries should be returned.
	result, err = regularUserClient.EntryIDs(nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.EntryIDs) != servertest.EntryCount {
		t.Errorf(`Unexpected number of entry IDs: got %d, want %d`, len(result.EntryIDs), servertest.EntryCount)
	}

	if result.Total != servertest.EntryCount {
		t.Errorf(`Unexpected total: got %d, want %d`, result.Total, servertest.EntryCount)
	}

	// Filter by status=unread: all entries should be unread initially.
	unreadResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: miniflux.EntryStatusUnread})
	if err != nil {
		t.Fatal(err)
	}

	if len(unreadResult.EntryIDs) != servertest.EntryCount {
		t.Errorf(`Unexpected number of unread entry IDs: got %d, want %d`, len(unreadResult.EntryIDs), servertest.EntryCount)
	}

	// Mark one entry as read and verify status filter results update.
	firstEntryID := entries[0].ID
	if err := regularUserClient.UpdateEntries([]int64{firstEntryID}, miniflux.EntryStatusRead); err != nil {
		t.Fatal(err)
	}

	unreadResult, err = regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: miniflux.EntryStatusUnread})
	if err != nil {
		t.Fatal(err)
	}

	if len(unreadResult.EntryIDs) != servertest.EntryCount-1 {
		t.Errorf(`Unexpected number of unread entry IDs after marking one as read: got %d, want %d`, len(unreadResult.EntryIDs), servertest.EntryCount-1)
	}

	if unreadResult.Total != servertest.EntryCount-1 {
		t.Errorf(`Unexpected unread total after marking one as read: got %d, want %d`, unreadResult.Total, servertest.EntryCount-1)
	}

	for _, id := range unreadResult.EntryIDs {
		if id == firstEntryID {
			t.Errorf(`Expected no entry %d in the unread entry IDs, got %v`, firstEntryID, unreadResult.EntryIDs)
		}
	}

	readResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: miniflux.EntryStatusRead})
	if err != nil {
		t.Fatal(err)
	}

	if len(readResult.EntryIDs) != 1 || readResult.EntryIDs[0] != firstEntryID {
		t.Errorf(`Unexpected read entry IDs: got %v, want [%d]`, readResult.EntryIDs, firstEntryID)
	}

	// Pagination: limit=1 should return 1 entry but total reflects the full unread count.
	pagedResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: miniflux.EntryStatusUnread, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}

	if len(pagedResult.EntryIDs) != 1 {
		t.Fatalf(`Unexpected number of entry IDs with limit=1: got %d, want 1`, len(pagedResult.EntryIDs))
	}

	if pagedResult.Total != servertest.EntryCount-1 {
		t.Errorf(`Unexpected total with limit=1: got %d, want %d`, pagedResult.Total, servertest.EntryCount-1)
	}

	// offset=1 should skip the first entry.
	offsetResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: miniflux.EntryStatusUnread, Limit: 1, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}

	if len(offsetResult.EntryIDs) != 1 {
		t.Fatalf(`Unexpected number of entry IDs with limit=1 offset=1: got %d, want 1`, len(offsetResult.EntryIDs))
	}

	if offsetResult.EntryIDs[0] == pagedResult.EntryIDs[0] {
		t.Errorf(`Expected different entry IDs at offsets 0 and 1, got %d for both`, offsetResult.EntryIDs[0])
	}

	// Filter by starred=true: initially no starred entries.
	starredResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Starred: new(true)})
	if err != nil {
		t.Fatal(err)
	}

	if len(starredResult.EntryIDs) != 0 {
		t.Errorf(`Expected no starred entry IDs before starring, got %d`, len(starredResult.EntryIDs))
	}

	// Star the first entry and verify it appears in starred results.
	if err := regularUserClient.ToggleStarred(firstEntryID); err != nil {
		t.Fatal(err)
	}

	starredResult, err = regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Starred: new(true)})
	if err != nil {
		t.Fatal(err)
	}

	if len(starredResult.EntryIDs) != 1 {
		t.Fatalf(`Unexpected number of starred entry IDs: got %d, want 1`, len(starredResult.EntryIDs))
	}

	if starredResult.Total != 1 {
		t.Errorf(`Unexpected starred total: got %d, want 1`, starredResult.Total)
	}

	if starredResult.EntryIDs[0] != firstEntryID {
		t.Errorf(`Unexpected starred entry ID: got %d, want %d`, starredResult.EntryIDs[0], firstEntryID)
	}

	// starred=false should exclude the starred entry.
	notStarredResult, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Starred: new(false)})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range notStarredResult.EntryIDs {
		if id == firstEntryID {
			t.Errorf(`Expected no entry %d in the entry IDs that are not starred, got %v`, firstEntryID, notStarredResult.EntryIDs)
		}
	}

	// Pagination with offset past the single starred result should return 0 entries but total 1.
	pagedStarred, err := regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Starred: new(true), Offset: 1})
	if err != nil {
		t.Fatal(err)
	}

	if len(pagedStarred.EntryIDs) != 0 {
		t.Errorf(`Expected no entry IDs past the only starred entry, got %d`, len(pagedStarred.EntryIDs))
	}

	if pagedStarred.Total != 1 {
		t.Errorf(`Unexpected starred total past the only entry: got %d, want 1`, pagedStarred.Total)
	}

	// Unstarring the entry should remove it from starred=true results.
	if err := regularUserClient.ToggleStarred(firstEntryID); err != nil {
		t.Fatal(err)
	}

	starredResult, err = regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Starred: new(true)})
	if err != nil {
		t.Fatal(err)
	}

	if len(starredResult.EntryIDs) != 0 {
		t.Errorf(`Expected no starred entry IDs after unstarring, got %d`, len(starredResult.EntryIDs))
	}

	if starredResult.Total != 0 {
		t.Errorf(`Unexpected starred total after unstarring: got %d, want 0`, starredResult.Total)
	}

	// An invalid status value should return 400.
	_, err = regularUserClient.EntryIDs(&miniflux.EntryIDsFilter{Status: "maybe"})
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Listing entry IDs with an invalid status: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestUpdateEntryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	entryUpdateRequest := &miniflux.EntryModificationRequest{
		Title:   new("New title"),
		Content: new("New content"),
	}

	updatedEntry, err := regularUserClient.UpdateEntry(entryID, entryUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedEntry.Title != "New title" {
		t.Errorf(`Unexpected title: got %q, want %q`, updatedEntry.Title, "New title")
	}

	if updatedEntry.Content != "New content" {
		t.Errorf(`Unexpected content: got %q, want %q`, updatedEntry.Content, "New content")
	}

	entry, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Title != "New title" {
		t.Errorf(`Unexpected title: got %q, want %q`, entry.Title, "New title")
	}

	if entry.Content != "New content" {
		t.Errorf(`Unexpected content: got %q, want %q`, entry.Content, "New content")
	}
}

func TestToggleStarredEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, regularTestUser := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	if err := regularUserClient.ToggleStarred(entryID); err != nil {
		t.Fatal(err)
	}

	entry, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if !entry.Starred {
		t.Errorf(`Unexpected starred flag: got %t, want %t`, entry.Starred, true)
	}

	// The bookmark route is an alias of the star route.
	path := fmt.Sprintf("/v1/entries/%d/bookmark", entry.ID)
	if status := requestStatus(t, regularTestUser, http.MethodPut, path); status != http.StatusNoContent {
		t.Errorf(`Unexpected status code when toggling the bookmark: got %d, want %d`, status, http.StatusNoContent)
	}

	entry, err = regularUserClient.Entry(entry.ID)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Starred {
		t.Errorf(`Unexpected starred flag: got %t, want %t`, entry.Starred, false)
	}

	if err := regularUserClient.ToggleStarred(nonexistentID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Toggling the starred flag of a nonexistent entry: got error %v, want %v`, err, miniflux.ErrNotFound)
	}

	otherUserClient, _ := newRegularUser(t)

	otherFeedID := fixture.Subscribe(t, otherUserClient)

	otherUserEntryID := servertest.FeedEntries(t, otherUserClient, otherFeedID)[0].ID

	if err := regularUserClient.ToggleStarred(otherUserEntryID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Toggling the starred flag of an entry of another user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestShareEntryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	entryBeforeShare, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	shareCode, err := regularUserClient.ShareEntry(entryID)
	if err != nil {
		t.Fatal(err)
	}
	if len(shareCode) < 8 {
		t.Errorf(`Unexpected share code: got %q, want at least 8 characters`, shareCode)
	}

	existingShareCode, err := regularUserClient.ShareEntry(entryID)
	if err != nil {
		t.Fatal(err)
	}
	if existingShareCode != shareCode {
		t.Errorf(`Unexpected share code when sharing again: got %q, want %q`, existingShareCode, shareCode)
	}

	entryAfterShare, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if entryAfterShare.ShareCode != shareCode {
		t.Errorf(`Unexpected share code of the entry: got %q, want %q`, entryAfterShare.ShareCode, shareCode)
	}

	if !entryAfterShare.ChangedAt.After(entryBeforeShare.ChangedAt) {
		t.Errorf(`Expected sharing to update the change date, got %v before and %v after`, entryBeforeShare.ChangedAt, entryAfterShare.ChangedAt)
	}

	if err := regularUserClient.UnshareEntry(entryID); err != nil {
		t.Fatal(err)
	}

	entryAfterUnshare, err := regularUserClient.Entry(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if entryAfterUnshare.ShareCode != "" {
		t.Errorf(`Unexpected share code after unsharing: got %q, want ""`, entryAfterUnshare.ShareCode)
	}

	if !entryAfterUnshare.ChangedAt.After(entryAfterShare.ChangedAt) {
		t.Errorf(`Expected unsharing to update the change date, got %v before and %v after`, entryAfterShare.ChangedAt, entryAfterUnshare.ChangedAt)
	}

	if _, err = regularUserClient.ShareEntry(nonexistentID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Sharing a nonexistent entry: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
	if err = regularUserClient.UnshareEntry(nonexistentID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Unsharing a nonexistent entry: got error %v, want %v`, err, miniflux.ErrNotFound)
	}

	otherUserClient, _ := newRegularUser(t)

	otherFeedID := fixture.Subscribe(t, otherUserClient)

	otherUserEntryID := servertest.FeedEntries(t, otherUserClient, otherFeedID)[0].ID
	if _, err = regularUserClient.ShareEntry(otherUserEntryID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Sharing an entry of another user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
	if err = regularUserClient.UnshareEntry(otherUserEntryID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Unsharing an entry of another user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestSaveEntryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	if err := regularUserClient.SaveEntry(entryID); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Saving an entry without an integration: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestFetchContentEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entryID := servertest.FeedEntries(t, regularUserClient, feedID)[0].ID

	content, err := regularUserClient.FetchEntryOriginalContent(entryID)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(content, servertest.ArticleText) {
		t.Errorf(`Unexpected content: got %q, want it to contain %q`, content, servertest.ArticleText)
	}
}

func TestFlushHistoryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, regularTestUser := newRegularUser(t)

	feedID := fixture.Subscribe(t, regularUserClient)

	entries := servertest.FeedEntries(t, regularUserClient, feedID)

	// The API replies before the history is flushed in the background.
	waitForNoReadEntries := func() {
		t.Helper()

		deadline := time.Now().Add(5 * time.Second)
		for {
			readEntries, err := regularUserClient.Entries(&miniflux.Filter{Status: miniflux.EntryStatusRead})
			if err != nil {
				t.Fatal(err)
			}
			if readEntries.Total == 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf(`Expected no read entries after flushing the history, got %d`, readEntries.Total)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	if err := regularUserClient.UpdateEntries([]int64{entries[0].ID, entries[1].ID}, miniflux.EntryStatusRead); err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.FlushHistory(); err != nil {
		t.Fatal(err)
	}
	waitForNoReadEntries()

	// The endpoint also accepts the DELETE method, which the client does not use.
	if err := regularUserClient.UpdateEntries([]int64{entries[2].ID}, miniflux.EntryStatusRead); err != nil {
		t.Fatal(err)
	}

	if status := requestStatus(t, regularTestUser, http.MethodDelete, "/v1/flush-history"); status != http.StatusAccepted {
		t.Fatalf(`Unexpected status code when flushing the history with DELETE: got %d, want %d`, status, http.StatusAccepted)
	}
	waitForNoReadEntries()
}

func TestImportFeedEntryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	client, _ := newRegularUser(t)

	feedID := fixture.Subscribe(t, client)

	payload := map[string]any{
		"title":        "Imported Entry",
		"url":          "https://example.org/imported-entry",
		"content":      "Hello world",
		"external_id":  "integration-test-entry-1",
		"status":       miniflux.EntryStatusUnread,
		"starred":      false,
		"published_at": 0,
	}

	firstID, err := client.ImportFeedEntry(feedID, payload)
	if err != nil {
		t.Fatal(err)
	}

	if firstID == 0 {
		t.Errorf(`Unexpected entry ID: got %d, want nonzero`, firstID)
	}

	// Importing the same external ID again returns the existing entry.
	secondID, err := client.ImportFeedEntry(feedID, payload)
	if err != nil {
		t.Fatal(err)
	}

	if secondID != firstID {
		t.Errorf(`Unexpected entry ID on re-import: got %d, want %d`, secondID, firstID)
	}

	entries, err := client.FeedEntries(feedID, nil)
	if err != nil {
		t.Fatal(err)
	}

	var imported *miniflux.Entry
	for _, entry := range entries.Entries {
		if entry.ID == firstID {
			imported = entry
			break
		}
	}
	if imported == nil {
		t.Fatalf(`Imported entry %d not found in feed entries`, firstID)
	}
	if imported.Tags == nil {
		t.Errorf(`Expected imported entry tags to be an empty array, got null`)
	}
}

func TestFetchAtomContentSrc(t *testing.T) {
	t.Parallel()
	client, user := newRegularUser(t)
	var sourceRequests, storyRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			w.Header().Set("Content-Type", "application/atom+xml")
			fmt.Fprint(w, `<feed xmlns="http://www.w3.org/2005/Atom"><title>Example</title>
				<entry><id>urn:example:1</id><title>Story</title><link href="/story"/>
				<summary>Preview</summary><content src="/full"/></entry></feed>`)
		case "/full":
			w.Header().Set("Content-Type", "text/html")
			if sourceRequests.Add(1) < 3 {
				fmt.Fprint(w, "<article>Full text</article>")
			} else {
				fmt.Fprint(w, "<p>No matching article</p>")
			}
		case "/story":
			if storyRequests.Add(1) == 1 {
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, "<article>Fallback text</article>")
			} else {
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	feedID, err := client.CreateFeed(&miniflux.FeedCreationRequest{FeedURL: server.URL + "/feed", ScraperRules: "article"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := client.FeedEntries(feedID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Entries) != 1 || sourceRequests.Load() != 0 || storyRequests.Load() != 0 {
		t.Fatal("Expected one entry and no automatic content requests")
	}
	entryID := entries.Entries[0].ID
	content, err := client.FetchEntryOriginalContent(entryID)
	if err != nil || !strings.Contains(content, "Full text") {
		t.Fatalf("Expected external content, got %q, error %v", content, err)
	}
	checkSaved := func(want string) {
		t.Helper()
		entry, err := client.Entry(entryID)
		if err != nil {
			t.Fatal(err)
		}
		if entry.URL != server.URL+"/story" || !strings.Contains(entry.Content, want) {
			t.Fatalf("Expected original link and %q, got %q and %q", want, entry.URL, entry.Content)
		}
	}
	checkSaved("Preview")

	path := fmt.Sprintf("/v1/entries/%d/fetch-content?update_content=true", entryID)
	for _, want := range []struct {
		status  int
		content string
	}{
		{http.StatusOK, "Full text"},
		{http.StatusOK, "Fallback text"},
		{http.StatusInternalServerError, "Fallback text"},
	} {
		if status := requestStatus(t, user, http.MethodGet, path); status != want.status {
			t.Fatalf("Unexpected fetch status: got %d, want %d", status, want.status)
		}
		checkSaved(want.content)
	}
}
