// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build noprometheus

package metric // import "miniflux.app/v2/internal/metric"

import (
	"context"
	"net/http"
	"time"

	"miniflux.app/v2/internal/storage"
)

const (
	StatusSuccess = "success"
	StatusError   = "error"
)

var (
	BackgroundFeedRefreshDuration histogram
	ScraperRequestDuration        histogram
	ArchiveEntriesDuration        histogram
)

type histogram struct{}

func (h histogram) WithLabelValues(...string) histogram { return h }
func (histogram) Observe(float64)                       {}

type collector struct{}

func NewCollector(*storage.Storage, time.Duration) *collector { return &collector{} }
func (*collector) GatherStorageMetrics(context.Context)       {}

func Handler() http.Handler {
	return http.NotFoundHandler()
}
