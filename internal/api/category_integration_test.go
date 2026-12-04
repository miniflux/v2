// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"slices"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestCreateCategoryEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	categoryName := "My category"
	category, err := regularUserClient.CreateCategory(categoryName)
	if err != nil {
		t.Fatal(err)
	}

	if category.ID == 0 {
		t.Errorf(`Unexpected category ID: got %d, want nonzero`, category.ID)
	}

	if category.UserID <= 0 {
		t.Errorf(`Unexpected user ID: got %d, want positive`, category.UserID)
	}

	if category.Title != categoryName {
		t.Errorf(`Unexpected title: got %q, want %q`, category.Title, categoryName)
	}

	if category.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, category.HideGlobally, false)
	}
}

func TestCreateCategoryWithEmptyTitle(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.CreateCategory("")
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a category with an empty title: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestCannotCreateDuplicatedCategory(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)
	categoryName := "My category"

	if _, err := regularUserClient.CreateCategory(categoryName); err != nil {
		t.Fatal(err)
	}

	if _, err := regularUserClient.CreateCategory(categoryName); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a duplicate category: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestCreateCategoryWithOptions(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	newCategory, err := regularUserClient.CreateCategoryWithOptions(&miniflux.CategoryCreationRequest{
		Title:        "My category",
		HideGlobally: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	categories, err := regularUserClient.Categories()
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(categories, func(category *miniflux.Category) bool {
		return category.ID == newCategory.ID
	})
	if index == -1 {
		t.Fatalf(`Expected category %d in the list of categories, got %v`, newCategory.ID, categories)
	}

	if categories[index].Title != newCategory.Title {
		t.Errorf(`Unexpected title: got %q, want %q`, categories[index].Title, newCategory.Title)
	}
	if !categories[index].HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, categories[index].HideGlobally, true)
	}
}

func TestUpdateCategoryEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	categoryName := "My category"
	category, err := regularUserClient.CreateCategory(categoryName)
	if err != nil {
		t.Fatal(err)
	}

	updatedCategory, err := regularUserClient.UpdateCategory(category.ID, "new title")
	if err != nil {
		t.Fatal(err)
	}

	if updatedCategory.ID != category.ID {
		t.Errorf(`Unexpected category ID: got %d, want %d`, updatedCategory.ID, category.ID)
	}

	if updatedCategory.UserID != regularTestUser.ID {
		t.Errorf(`Unexpected user ID: got %d, want %d`, updatedCategory.UserID, regularTestUser.ID)
	}

	if updatedCategory.Title != "new title" {
		t.Errorf(`Unexpected title: got %q, want %q`, updatedCategory.Title, "new title")
	}

	if updatedCategory.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, updatedCategory.HideGlobally, false)
	}
}

func TestUpdateCategoryWithOptions(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	newCategory, err := regularUserClient.CreateCategoryWithOptions(&miniflux.CategoryCreationRequest{
		Title: "My category",
	})
	if err != nil {
		t.Fatal(err)
	}

	updatedCategory, err := regularUserClient.UpdateCategoryWithOptions(newCategory.ID, &miniflux.CategoryModificationRequest{
		Title: new("new title"),
	})
	if err != nil {
		t.Fatal(err)
	}

	if updatedCategory.ID != newCategory.ID {
		t.Errorf(`Unexpected category ID: got %d, want %d`, updatedCategory.ID, newCategory.ID)
	}

	if updatedCategory.Title != "new title" {
		t.Errorf(`Unexpected title: got %q, want %q`, updatedCategory.Title, "new title")
	}

	if updatedCategory.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, updatedCategory.HideGlobally, false)
	}

	updatedCategory, err = regularUserClient.UpdateCategoryWithOptions(newCategory.ID, &miniflux.CategoryModificationRequest{
		HideGlobally: new(true),
	})
	if err != nil {
		t.Fatal(err)
	}

	if updatedCategory.ID != newCategory.ID {
		t.Errorf(`Unexpected category ID: got %d, want %d`, updatedCategory.ID, newCategory.ID)
	}

	if updatedCategory.Title != "new title" {
		t.Errorf(`Unexpected title: got %q, want %q`, updatedCategory.Title, "new title")
	}

	if !updatedCategory.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, updatedCategory.HideGlobally, true)
	}

	updatedCategory, err = regularUserClient.UpdateCategoryWithOptions(newCategory.ID, &miniflux.CategoryModificationRequest{
		HideGlobally: new(false),
	})
	if err != nil {
		t.Fatal(err)
	}

	if updatedCategory.ID != newCategory.ID {
		t.Errorf(`Unexpected category ID: got %d, want %d`, updatedCategory.ID, newCategory.ID)
	}

	if updatedCategory.Title != "new title" {
		t.Errorf(`Unexpected title: got %q, want %q`, updatedCategory.Title, "new title")
	}

	if updatedCategory.HideGlobally {
		t.Errorf(`Unexpected hide globally value: got %t, want %t`, updatedCategory.HideGlobally, false)
	}
}

func TestUpdateNonexistentCategory(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.UpdateCategory(nonexistentID, "new title")
	if !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Updating a nonexistent category: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestDeleteCategoryEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	categoryName := "My category"
	category, err := regularUserClient.CreateCategory(categoryName)
	if err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.DeleteCategory(category.ID); err != nil {
		t.Fatal(err)
	}

	categories, err := regularUserClient.Categories()
	if err != nil {
		t.Fatal(err)
	}

	for _, remainingCategory := range categories {
		if remainingCategory.ID == category.ID {
			t.Errorf(`Expected no category %d after deletion, got one`, category.ID)
		}
	}
}

func TestCannotDeleteNonexistentCategory(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	err := client.DeleteCategory(nonexistentID)
	if !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Deleting a nonexistent category: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestCannotDeleteCategoryOfAnotherUser(t *testing.T) {
	t.Parallel()

	adminClient := newAdminClient(t)
	regularUserClient, _ := newRegularUser(t)

	category, err := regularUserClient.CreateCategory("My category")
	if err != nil {
		t.Fatal(err)
	}

	err = adminClient.DeleteCategory(category.ID)
	if !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Deleting a category of another user as an admin: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestGetCategoriesEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	category, err := regularUserClient.CreateCategory("My category")
	if err != nil {
		t.Fatal(err)
	}

	categories, err := regularUserClient.Categories()
	if err != nil {
		t.Fatal(err)
	}

	if len(categories) != 2 {
		t.Fatalf(`Unexpected number of categories: got %d, want 2`, len(categories))
	}

	if categories[0].UserID != regularTestUser.ID {
		t.Errorf(`Unexpected user ID: got %d, want %d`, categories[0].UserID, regularTestUser.ID)
	}

	if categories[0].Title != "All" {
		t.Errorf(`Unexpected title: got %q, want %q`, categories[0].Title, "All")
	}

	if categories[0].FeedCount != nil {
		t.Errorf(`Unexpected feed count: got %d, want nil`, *categories[0].FeedCount)
	}

	if categories[0].TotalUnread != nil {
		t.Errorf(`Unexpected total unread: got %d, want nil`, *categories[0].TotalUnread)
	}

	if categories[1].ID != category.ID {
		t.Errorf(`Unexpected category ID: got %d, want %d`, categories[1].ID, category.ID)
	}

	if categories[1].UserID != regularTestUser.ID {
		t.Errorf(`Unexpected user ID: got %d, want %d`, categories[1].UserID, regularTestUser.ID)
	}

	if categories[1].Title != "My category" {
		t.Errorf(`Unexpected title: got %q, want %q`, categories[1].Title, "My category")
	}

	if categories[1].FeedCount != nil {
		t.Errorf(`Unexpected feed count: got %d, want nil`, *categories[1].FeedCount)
	}

	if categories[1].TotalUnread != nil {
		t.Errorf(`Unexpected total unread: got %d, want nil`, *categories[1].TotalUnread)
	}

	categories, err = regularUserClient.CategoriesWithCounters()
	if err != nil {
		t.Fatal(err)
	}

	if len(categories) != 2 {
		t.Fatalf(`Unexpected number of categories: got %d, want 2`, len(categories))
	}

	if categories[1].FeedCount == nil {
		t.Fatal(`Expected a feed count, got nil`)
	}

	if categories[1].TotalUnread == nil {
		t.Fatal(`Expected a total unread, got nil`)
	}

	expectedCounterValue := 0
	if *categories[1].FeedCount != expectedCounterValue {
		t.Errorf(`Unexpected feed count: got %d, want %d`, *categories[1].FeedCount, expectedCounterValue)
	}

	if *categories[1].TotalUnread != expectedCounterValue {
		t.Errorf(`Unexpected total unread: got %d, want %d`, *categories[1].TotalUnread, expectedCounterValue)
	}
}

func TestMarkCategoryAsReadEndpoint(t *testing.T) {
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

	if err := regularUserClient.MarkCategoryAsRead(category.ID); err != nil {
		t.Fatal(err)
	}

	for _, entry := range servertest.FeedEntries(t, regularUserClient, feedID) {
		if entry.Status != miniflux.EntryStatusRead {
			t.Errorf(`Unexpected status of entry %d: got %q, want %q`, entry.ID, entry.Status, miniflux.EntryStatusRead)
		}
	}
}

func TestRefreshCategoryEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, _ := newRegularUser(t)

	feed, err := regularUserClient.Feed(fixture.Subscribe(t, regularUserClient))
	if err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.RefreshCategory(feed.Category.ID); err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.RefreshCategory(0); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Refreshing category 0: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}

	if err := regularUserClient.RefreshCategory(nonexistentID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Refreshing a nonexistent category: got error %v, want %v`, err, miniflux.ErrNotFound)
	}

	otherUserClient, _ := newRegularUser(t)
	otherCategory, err := otherUserClient.CreateCategory("Other category")
	if err != nil {
		t.Fatal(err)
	}

	if err := regularUserClient.RefreshCategory(otherCategory.ID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Refreshing a category of another user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}
