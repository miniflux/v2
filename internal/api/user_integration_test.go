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
		t.Errorf(`The password must not be returned, got %q`, user.Password)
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
		t.Fatalf(`Invalid username, got %q instead of %q`, user.Username, adminUsername)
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
		t.Fatal(`The admin user is missing from the list of users`)
	}
	adminUser := users[index]

	if adminUser.ID == 0 {
		t.Fatalf(`Invalid userID, got "%v"`, adminUser.ID)
	}

	if !adminUser.IsAdmin {
		t.Fatalf(`Invalid role, got "%v"`, adminUser.IsAdmin)
	}

	checkDefaultUserSettings(t, &adminUser)
}

func TestGetUsersEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)
	_, err := regularUserClient.Users()
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Fatalf(`Regular users should not have access to the users endpoint, got %v`, err)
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
		t.Fatalf(`Invalid username, got "%v" instead of "%v"`, regularTestUser.Username, username)
	}

	if regularTestUser.IsAdmin {
		t.Fatalf(`Invalid role, got "%v"`, regularTestUser.IsAdmin)
	}

	checkDefaultUserSettings(t, regularTestUser)
}

func TestCreateUserEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)
	_, err := regularUserClient.CreateUser(randomUsername(), regularUserPassword, false)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Fatalf(`Regular users should not have access to the create user endpoint, got %v`, err)
	}
}

func TestCannotCreateDuplicateUser(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	_, err := client.CreateUser(adminUsername, adminPassword, true)
	if !errors.Is(err, miniflux.ErrBadRequest) {
		t.Fatalf(`Duplicated users should not be allowed, got %v`, err)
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
		t.Fatalf(`The user should be removed once the delete request returns, got error: %v`, err)
	}
}

func TestRemoveUserEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	err := regularUserClient.DeleteUser(regularTestUser.ID)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Fatalf(`Regular users should not have access to the remove user endpoint, got %v`, err)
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
		t.Errorf(`The password field must be empty, got "%v"`, userByID.Password)
	}

	checkSameUser(t, userByID, user)
}

func TestGetUserByIDEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	_, err := regularUserClient.UserByID(regularTestUser.ID)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Fatalf(`Regular users should not have access to the user by ID endpoint, got %v`, err)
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
		t.Errorf(`The password field must be empty, got "%v"`, userByUsername.Password)
	}

	checkSameUser(t, userByUsername, user)
}

func TestGetUserByUsernameEndpointAsRegularUser(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)
	_, err := regularUserClient.UserByUsername(regularTestUser.Username)
	if !errors.Is(err, miniflux.ErrForbidden) {
		t.Fatalf(`Regular users should not have access to the user by username endpoint, got %v`, err)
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
		t.Fatalf(`Invalid theme, got "%v"`, updatedUser.Theme)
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
		t.Fatalf(`Invalid external font hosts, got "%v"`, updatedUser.ExternalFontHosts)
	}
}

func TestUpdateUserEndpointByChangingExternalFontsWithInvalidValue(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	userUpdateRequest := &miniflux.UserModificationRequest{
		ExternalFontHosts: new("'self' *"),
	}

	if _, err := regularUserClient.UpdateUser(regularTestUser.ID, userUpdateRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Fatalf(`Updating the user with an invalid external font host should raise an error, got %v`, err)
	}
}

func TestUpdateUserEndpointByChangingKeepFilterEntryRules(t *testing.T) {
	t.Parallel()

	regularUserClient, regularTestUser := newRegularUser(t)

	invalidRequest := &miniflux.UserModificationRequest{
		KeepFilterEntryRules: new("EntryDate=max-age:30days"),
	}

	if _, err := regularUserClient.UpdateUser(regularTestUser.ID, invalidRequest); !errors.Is(err, miniflux.ErrBadRequest) {
		t.Fatalf(`Updating the user with an invalid date filter rule should raise an error, got %v`, err)
	}

	validRequest := &miniflux.UserModificationRequest{
		KeepFilterEntryRules: new("EntryDate=max-age:30d\n"),
	}

	updatedUser, err := regularUserClient.UpdateUser(regularTestUser.ID, validRequest)
	if err != nil {
		t.Fatal(err)
	}

	if updatedUser.KeepFilterEntryRules != "EntryDate=max-age:30d\n" {
		t.Fatalf(`Invalid keep filter entry rules, got %q`, updatedUser.KeepFilterEntryRules)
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
		t.Fatalf(`Invalid custom JS, got %q`, updatedUser.CustomJS)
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
		t.Fatalf(`Updating the user with an invalid theme should raise an error, got %v`, err)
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
		t.Fatalf(`Regular users should not be able to update other users, got %v`, err)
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
			t.Errorf(`Status for entry %d was %q instead of %q`, entry.ID, entry.Status, miniflux.EntryStatusRead)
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
		t.Fatalf(`Non-admin users should not be able to mark another user as read, got %v`, err)
	}
}

func TestFetchIntegrationsStatusEndpoint(t *testing.T) {
	t.Parallel()

	regularUserClient, _ := newRegularUser(t)

	hasIntegrations, err := regularUserClient.IntegrationsStatus()
	if err != nil {
		t.Fatalf("Failed to fetch integrations status: %v", err)
	}

	if hasIntegrations {
		t.Fatalf("New user should not have integrations configured")
	}
}
