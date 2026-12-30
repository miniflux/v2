// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"net/http"
	"time"

	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
)

func (h *handler) markCategoryFeedAsRead(w http.ResponseWriter, r *http.Request) {
	before, err := markReadCutoff(r, time.Now())
	if err != nil {
		response.HTMLBadRequest(w, r, err)
		return
	}

	feedID := request.RouteInt64Param(r, "feedID")
	categoryID := request.RouteInt64Param(r, "categoryID")
	userID := request.UserID(r)

	exists, err := h.store.CategoryFeedExists(userID, categoryID, feedID)
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}
	if !exists {
		response.HTMLNotFound(w, r)
		return
	}

	checkedAt, err := h.store.CheckedAt(userID, feedID)
	if err != nil {
		response.HTMLNotFound(w, r)
		return
	}

	if before != nil {
		checkedAt = *before
	}
	if err = h.store.MarkFeedAsRead(userID, feedID, checkedAt); err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	response.HTMLRedirect(w, r, h.routePath("/category/%d/feeds", categoryID))
}
