// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"errors"
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestGetEntryPage(t *testing.T) {
	scenarios := []struct {
		name       string
		total      int
		wantOffset int
		wantRows   int
	}{
		{"valid last page", 21, 20, 1},
		{"offset at end", 20, 0, 10},
		{"offset past end", 9, 0, 9},
		{"no matches", 0, 20, 0},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			all := make(model.Entries, scenario.total)
			entries, count, offset, err := getEntryPage(20, func(offset int) (model.Entries, int, error) {
				if offset >= len(all) {
					return nil, len(all), nil
				}
				return all[offset:min(offset+10, len(all))], len(all), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if count != scenario.total || offset != scenario.wantOffset || len(entries) != scenario.wantRows {
				t.Errorf("Got count=%d offset=%d rows=%d, want count=%d offset=%d rows=%d", count, offset, len(entries), scenario.total, scenario.wantOffset, scenario.wantRows)
			}
		})
	}
}

func TestGetEntryPageReturnsFirstPageError(t *testing.T) {
	wantErr := errors.New("unable to fetch first page")
	_, _, _, err := getEntryPage(20, func(offset int) (model.Entries, int, error) {
		if offset == 0 {
			return nil, 0, wantErr
		}
		return nil, 20, nil
	})
	if !errors.Is(err, wantErr) {
		t.Errorf("Got error %v, want %v", err, wantErr)
	}
}
