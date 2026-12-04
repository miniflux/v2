// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api // import "miniflux.app/v2/internal/api"

import (
	"errors"
	"net/http"

	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
	"miniflux.app/v2/internal/locale"
	"miniflux.app/v2/internal/reader/opml"
	"miniflux.app/v2/internal/storage"
)

func (h *handler) exportFeedsHandler(w http.ResponseWriter, r *http.Request) {
	opmlHandler := opml.NewHandler(h.store)
	opmlExport, err := opmlHandler.Export(request.UserID(r))
	if err != nil {
		response.JSONServerError(w, r, err)
		return
	}

	response.XML(w, r, opmlExport)
}

func (h *handler) importFeedsHandler(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	opmlHandler := opml.NewHandler(h.store)
	result, err := opmlHandler.Import(request.UserID(r), r.Body)
	if err != nil {
		switch {
		case errors.Is(err, opml.ErrInvalidDocument):
			response.JSONBadRequest(w, r, err)
		case errors.Is(err, storage.ErrNoCategory):
			response.JSONBadRequest(w, r, locale.NewLocalizedError("error.feed_category_not_found").Error())
		default:
			response.JSONServerError(w, r, err)
		}
		return
	}

	skipped := make([]importSkippedFeed, 0, len(result.Skipped))
	for _, skippedFeed := range result.Skipped {
		skipped = append(skipped, importSkippedFeed{FeedURL: skippedFeed.FeedURL, Error: skippedFeed.Reason.String()})
	}

	response.JSONCreated(w, r, importFeedsResponse{
		Message:  "Feeds imported successfully",
		Created:  result.Created,
		Existing: result.Existing,
		Skipped:  skipped,
	})
}
