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

// checkDefaultUserSettings fails the test when a setting of the user is not the default of a new user.
func checkDefaultUserSettings(t *testing.T, user *miniflux.User) {
	t.Helper()

	if user.Password != "" {
		t.Errorf(`Unexpected password: got %q, want ""`, user.Password)
	}

	settings := []struct {
		name      string
		got, want any
	}{
		{"language", user.Language, "en_US"},
		{"theme", user.Theme, "light_serif"},
		{"timezone", user.Timezone, "UTC"},
		{"entries per page", user.EntriesPerPage, 100},
		{"display mode", user.DisplayMode, "standalone"},
		{"gesture navigation", user.GestureNav, "tap"},
		{"default reading speed", user.DefaultReadingSpeed, 265},
		{"CJK reading speed", user.CJKReadingSpeed, 500},
		{"feeds sorting order", user.FeedsSortingOrder, "unread_count"},
	}
	for _, setting := range settings {
		if setting.got != setting.want {
			t.Errorf(`Unexpected %s: got %v, want %v`, setting.name, setting.got, setting.want)
		}
	}
}

// checkSameUser fails the test when the users differ, ignoring the last login time that every API request updates.
func checkSameUser(t *testing.T, got, want *miniflux.User) {
	t.Helper()

	gotUser, wantUser := *got, *want
	gotUser.LastLoginAt, wantUser.LastLoginAt = nil, nil
	if gotUser != wantUser {
		t.Errorf(`Unexpected user: got %#v, want %#v`, gotUser, wantUser)
	}
}

func TestGetMeEndpoint(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	user, err := client.Me()
	if err != nil {
		t.Fatal(err)
	}

	if user.Username != adminUsername {
		t.Errorf(`Unexpected username: got %q, want %q`, user.Username, adminUsername)
	}
}

func TestGetUsersEndpointAsAdmin(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	users, err := client.Users()
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(users, func(user miniflux.User) bool {
		return user.Username == adminUsername
	})
	if index == -1 {
		t.Fatal(`Expected the admin user in the list of users, got none`)
	}
	adminUser := users[index]

	if adminUser.ID == 0 {
		t.Errorf(`Unexpected user ID: got %d, want nonzero`, adminUser.ID)
	}

	if !adminUser.IsAdmin {
		t.Errorf(`Unexpected admin flag: got %t, want %t`, adminUser.IsAdmin, true)
	}

	checkDefaultUserSettings(t, &adminUser)
}

func TestGetUsersEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)
	_, err := regularUserClient.Users()
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Listing users as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestCreateUserEndpointAsAdmin(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)

	username := randomUsername()
	regularTestUser, err := client.CreateUser(username, regularUserPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	deleteUserOnCleanup(t, regularTestUser.ID)

	if regularTestUser.Username != username {
		t.Errorf(`Unexpected username: got %q, want %q`, regularTestUser.Username, username)
	}

	if regularTestUser.IsAdmin {
		t.Errorf(`Unexpected admin flag: got %t, want %t`, regularTestUser.IsAdmin, false)
	}

	checkDefaultUserSettings(t, regularTestUser)
}

func TestCreateUserEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)
	_, err := regularUserClient.CreateUser(randomUsername(), regularUserPassword, false)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Creating a user as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestCannotCreateDuplicateUser(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.CreateUser(adminUsername, adminPassword, true)
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Creating a duplicate user: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestRemoveUserEndpointAsAdmin(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	user, err := client.CreateUser(randomUsername(), regularUserPassword, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := client.DeleteUser(user.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := client.UserByID(user.ID); !errors.Is(err, miniflux.ErrNotFound) {
		t.Errorf(`Fetching a deleted user: got error %v, want %v`, err, miniflux.ErrNotFound)
	}
}

func TestRemoveUserEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	err := regularUserClient.DeleteUser(regularTestUser.ID)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Deleting a user as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestGetUserByIDEndpointAsAdmin(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	user, err := client.Me()
	if err != nil {
		t.Fatal(err)
	}

	userByID, err := client.UserByID(user.ID)
	if err != nil {
		t.Fatal(err)
	}

	if userByID.Password != "" {
		t.Errorf(`Unexpected password: got %q, want ""`, userByID.Password)
	}

	checkSameUser(t, userByID, user)
}

func TestGetUserByIDEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	_, err := regularUserClient.UserByID(regularTestUser.ID)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Fetching a user by ID as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestGetUserByUsernameEndpointAsAdmin(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	user, err := client.Me()
	if err != nil {
		t.Fatal(err)
	}

	userByUsername, err := client.UserByUsername(user.Username)
	if err != nil {
		t.Fatal(err)
	}

	if userByUsername.Password != "" {
		t.Errorf(`Unexpected password: got %q, want ""`, userByUsername.Password)
	}

	checkSameUser(t, userByUsername, user)
}

func TestGetUserByUsernameEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	_, err := regularUserClient.UserByUsername(regularTestUser.Username)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Fetching a user by username as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestUpdateUserEndpointByChangingDefaultTheme(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		Theme: new("dark_serif"),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.Theme != "dark_serif" {
		t.Errorf(`Unexpected theme: got %q, want %q`, updatedUser.Theme, "dark_serif")
	}
}

func TestUpdateUserEndpointByChangingFeedsSortingOrder(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		FeedsSortingOrder: new("alphabetical"),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.FeedsSortingOrder != "alphabetical" {
		t.Errorf(`Unexpected feeds sorting order: got %q, want %q`, updatedUser.FeedsSortingOrder, "alphabetical")
	}

	user, err := regularUserClient.Me()
	if err != nil {
		t.Fatal(err)
	}

	if user.FeedsSortingOrder != "alphabetical" {
		t.Errorf(`Unexpected stored feeds sorting order: got %q, want %q`, user.FeedsSortingOrder, "alphabetical")
	}
}

func TestUpdateUserEndpointByChangingFeedsSortingOrderToInvalidValue(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		FeedsSortingOrder: new("popularity"),
	}

	_, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating the user with an invalid feeds sorting order: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestUpdateUserEndpointByChangingExternalFonts(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		ExternalFontHosts: new("  fonts.example.org  "),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.ExternalFontHosts != "fonts.example.org" {
		t.Errorf(`Unexpected external font hosts: got %q, want %q`, updatedUser.ExternalFontHosts, "fonts.example.org")
	}
}

func TestUpdateUserEndpointByChangingExternalFontsWithInvalidValue(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		ExternalFontHosts: new("'self' *"),
	}

	if _, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating the user with an invalid external font host: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestUpdateUserEndpointByChangingKeepFilterEntryRules(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	invalidRequest := &miniflux.UserModificationRequest{
		KeepFilterEntryRules: new("EntryDate=max-age:30days"),
	}

	if _, err := regularUserClient.UpdateUser(regularTestUser.ID, invalidRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating the user with an invalid date filter rule: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}

	validRequest := &miniflux.UserModificationRequest{
		KeepFilterEntryRules: new("EntryDate=max-age:30d\n"),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, validRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.KeepFilterEntryRules != "EntryDate=max-age:30d\n" {
		t.Errorf(`Unexpected keep filter entry rules: got %q, want %q`, updatedUser.KeepFilterEntryRules, "EntryDate=max-age:30d\n")
	}
}

func TestUpdateUserEndpointByChangingCustomJS(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		CustomJS: new("alert('Hello, World!');"),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.CustomJS != "alert('Hello, World!');" {
		t.Errorf(`Unexpected custom JS: got %q, want %q`, updatedUser.CustomJS, "alert('Hello, World!');")
	}
}

func TestUpdateUserEndpointByChangingDefaultThemeToInvalidValue(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		Theme: new("invalid_theme"),
	}

	_, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest)
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Errorf(`Updating the user with an invalid theme: got error %v, want %v`, err, miniflux.ErrBadRequest)
	}
}

func TestRegularUsersCannotUpdateOtherUsers(t *testing.T) {
	t.Parallel()

	adminClient := newAdminClient(t)
	adminUser, err := adminClient.Me()
	if err != nil {
		t.Fatal(err)
	}

	regularUserClient, _ := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		Theme: new("dark_serif"),
	}

	_, err = regularUserClient.UpdateUser(adminUser.ID, userUpdateRequest)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Updating another user as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestMarkUserAsReadEndpoint(t *testing.T) {
	t.Parallel()

	fixture := servertest.NewFeedFixture(t)

	regularUserClient, regularTestUser := newRegularUser(t)
	feedID := fixture.Subscribe(t, regularUserClient)

	if err := regularUserClient.MarkAllAsRead(regularTestUser.ID); err != nil {
		t.Fatal(err)
	}

	for _, entry := range servertest.FeedEntries(t, regularUserClient, feedID) {
		if entry.Status != miniflux.EntryStatusRead {
			t.Errorf(`Unexpected status of entry %d: got %q, want %q`, entry.ID, entry.Status, miniflux.EntryStatusRead)
		}
	}
}

func TestCannotMarkUserAsReadAsOtherUser(t *testing.T) {
	t.Parallel()

	adminClient := newAdminClient(t)

	adminUser, err := adminClient.Me()
	if err != nil {
		t.Fatal(err)
	}

	regularUserClient, _ := newRegularUser(t)
	if err := regularUserClient.MarkAllAsRead(adminUser.ID); !errors.Is(err, miniflux.ErrForbidden) {
		t.Errorf(`Marking another user as read as a regular user: got error %v, want %v`, err, miniflux.ErrForbidden)
	}
}

func TestFetchIntegrationsStatusEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	hasIntegrations, err := regularUserClient.IntegrationsStatus()
	if err != nil {
		t.Fatal(err)
	}

	if hasIntegrations {
		t.Errorf(`Unexpected integrations status: got %t, want %t`, hasIntegrations, false)
	}
}
