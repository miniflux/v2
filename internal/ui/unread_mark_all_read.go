// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"errors"
	"net/http"
	"time"

	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
)

func (h *handler) markAllAsRead(w http.ResponseWriter, r *http.Request) {
	before, err := markReadCutoff(r, time.Now())
	if err != nil {
		response.JSONBadRequest(w, r, err)
		return
	}

	if err := h.store.MarkGloballyVisibleFeedsAsRead(request.UserID(r), before); err != nil {
		response.JSONServerError(w, r, err)
		return
	}

	response.JSON(w, r, "OK")
}

// Only an absent query selects the original, unrestricted action.
func markReadCutoff(r *http.Request, now time.Time) (*time.Time, error) {
	var age time.Duration
	switch r.URL.RawQuery {
	case "":
		return nil, nil
	case "older_than=24h":
		age = 24 * time.Hour
	case "older_than=7d":
		age = 7 * 24 * time.Hour
	case "older_than=30d":
		age = 30 * 24 * time.Hour
	default:
		return nil, errors.New("invalid mark-as-read age")
	}
	before := now.Add(-age)
	return &before, nil
}
