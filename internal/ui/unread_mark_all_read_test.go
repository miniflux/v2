// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMarkReadCutoff(t *testing.T) {
	now := time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC)
	for query, age := range map[string]time.Duration{
		"":                0,
		"?older_than=24h": 24 * time.Hour,
		"?older_than=7d":  7 * 24 * time.Hour,
		"?older_than=30d": 30 * 24 * time.Hour,
	} {
		r := httptest.NewRequest(http.MethodPost, "/mark-all-as-read"+query, nil)
		before, err := markReadCutoff(r, now)
		if err != nil {
			t.Fatal(err)
		}
		if age == 0 {
			if before != nil {
				t.Errorf("Expected no cutoff, got %v", before)
			}
		} else if before == nil || !before.Equal(now.Add(-age)) {
			t.Errorf("Cutoff for %q = %v, want %v", query, before, now.Add(-age))
		}
	}
}

func TestMarkReadRejectsInvalidAge(t *testing.T) {
	for _, query := range []string{"older_than", "older_than=", "older_than=0", "older_than=-7d", "older_than=1d", "older_than=7d&older_than=30d", "older_than=%zz", "older=7d"} {
		r := httptest.NewRequest(http.MethodPost, "/mark-all-as-read?"+query, nil)
		if _, err := markReadCutoff(r, time.Now()); err == nil {
			t.Errorf("Accepted invalid query %q", query)
		}
	}
}
