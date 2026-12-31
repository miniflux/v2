// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package form // import "miniflux.app/v2/internal/ui/form"

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestValid(t *testing.T) {
	settings := &SettingsForm{
		Theme:                   "default",
		Language:                "en_US",
		Timezone:                "UTC",
		EntryDirection:          "asc",
		EntriesPerPage:          50,
		DisplayMode:             "standalone",
		GestureNav:              "tap",
		DefaultReadingSpeed:     35,
		CJKReadingSpeed:         25,
		DefaultHomePage:         "unread",
		MediaPlaybackRate:       1.25,
		AlwaysOpenExternalLinks: true,
	}

	err := settings.Validate()
	if err != nil {
		t.Error(err)
	}
}

func TestSettingsFormFeedsSortingOrder(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader("feeds_sorting_order=alphabetical"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	settings := NewSettingsForm(request)
	if settings.FeedsSortingOrder != "alphabetical" {
		t.Errorf("unexpected feeds sorting order: got %q, want %q", settings.FeedsSortingOrder, "alphabetical")
	}

	user := &model.User{}
	settings.Merge(user)
	if user.FeedsSortingOrder != "alphabetical" {
		t.Errorf("unexpected user feeds sorting order: got %q, want %q", user.FeedsSortingOrder, "alphabetical")
	}
}
