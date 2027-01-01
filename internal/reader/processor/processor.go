// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"time"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/metric"
	"miniflux.app/v2/internal/model"
	"miniflux.app/v2/internal/proxyrotator"
	"miniflux.app/v2/internal/reader/fetcher"
	"miniflux.app/v2/internal/reader/filter"
	"miniflux.app/v2/internal/reader/readingtime"
	"miniflux.app/v2/internal/reader/rewrite"
	"miniflux.app/v2/internal/reader/sanitizer"
	"miniflux.app/v2/internal/reader/scraper"
	"miniflux.app/v2/internal/reader/urlcleaner"
	"miniflux.app/v2/internal/storage"
	"miniflux.app/v2/internal/urllib"
)

// ProcessFeedEntries downloads original web page for entries and apply filters.
func ProcessFeedEntries(store *storage.Storage, feed *model.Feed, userID int64, forceRefresh bool) {
	var filteredEntries model.Entries

	user, storeErr := store.UserByID(userID)
	if storeErr != nil {
		slog.Error("Database error", slog.Any("error", storeErr))
		return
	}

	// The errors are handled in RemoveTrackingParameters.
	parsedFeedURL, _ := url.Parse(feed.FeedURL)
	parsedSiteURL, _ := url.Parse(feed.SiteURL)

	blockRules := filter.ParseRules(user.BlockFilterEntryRules, feed.BlockFilterEntryRules)
	allowRules := filter.ParseRules(user.KeepFilterEntryRules, feed.KeepFilterEntryRules)
	slog.Debug("Filter rules",
		slog.String("user_block_filter_rules", user.BlockFilterEntryRules),
		slog.String("feed_block_filter_rules", feed.BlockFilterEntryRules),
		slog.String("user_keep_filter_rules", user.KeepFilterEntryRules),
		slog.String("feed_keep_filter_rules", feed.KeepFilterEntryRules),
		slog.Any("block_rules", blockRules),
		slog.Any("allow_rules", allowRules),
		slog.Int64("user_id", user.ID),
		slog.Int64("feed_id", feed.ID),
	)

	requestBuilder := fetcher.NewRequestBuilder().
		WithUserAgent(feed.UserAgent, config.Opts.HTTPClientUserAgent()).
		WithCookie(feed.Cookie, feed.FeedURL).
		WithTimeout(config.Opts.HTTPClientTimeout()).
		WithProxyRotator(proxyrotator.ProxyRotatorInstance).
		WithCustomFeedProxyURL(feed.ProxyURL).
		WithCustomApplicationProxyURL(config.Opts.HTTPClientProxyURL()).
		UseCustomApplicationProxyURL(feed.FetchViaProxy).
		IgnoreTLSErrors(feed.AllowSelfSignedCertificates).
		DisableHTTP2(feed.DisableHTTP2)

	// Processing older entries first ensures that their creation timestamp is lower than newer entries.
	for _, entry := range slices.Backward(feed.Entries) {
		slog.Debug("Processing entry",
			slog.Int64("user_id", user.ID),
			slog.String("entry_url", entry.URL),
			slog.String("entry_hash", entry.Hash),
			slog.String("entry_title", entry.Title),
			slog.Int64("feed_id", feed.ID),
			slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
		)

		if filter.IsBlockedEntry(blockRules, allowRules, feed, entry) {
			slog.Debug("Entry is blocked by filter rules",
				slog.Int64("user_id", user.ID),
				slog.String("entry_url", entry.URL),
				slog.String("entry_hash", entry.Hash),
				slog.String("entry_title", entry.Title),
				slog.Int64("feed_id", feed.ID),
				slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
				slog.String("filter_stage", "before_scrape"),
			)
			continue
		}

		parsedInputUrl, _ := url.Parse(entry.URL)
		if cleanedURL, err := urlcleaner.RemoveTrackingParameters(parsedFeedURL, parsedSiteURL, parsedInputUrl); err == nil {
			entry.URL = cleanedURL
		}

		webpageBaseURL := ""
		entry.URL = rewrite.RewriteEntryURL(feed, entry)
		entryIsNew := store.IsNewEntry(feed.ID, entry.Hash)
		contentExtractedSuccessfully := false
		if feed.Crawler && (entryIsNew || forceRefresh) {
			slog.Debug("Scraping entry",
				slog.Int64("user_id", user.ID),
				slog.String("entry_url", entry.URL),
				slog.String("entry_hash", entry.Hash),
				slog.String("entry_title", entry.Title),
				slog.Int64("feed_id", feed.ID),
				slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
				slog.Bool("entry_is_new", entryIsNew),
				slog.Bool("force_refresh", forceRefresh),
			)

			startTime := time.Now()

			scrapedPageBaseURL, extractedContent, scraperErr := scraper.ScrapeWebsite(
				requestBuilder,
				entry.URL,
				feed.ScraperRules,
			)

			if scrapedPageBaseURL != "" {
				webpageBaseURL = scrapedPageBaseURL
			}

			if config.Opts.HasMetricsCollector() {
				status := metric.StatusSuccess
				if scraperErr != nil {
					status = metric.StatusError
				}
				metric.ScraperRequestDuration.WithLabelValues(status).Observe(time.Since(startTime).Seconds())
			}

			if scraperErr != nil {
				slog.Warn("Unable to scrape entry",
					slog.Int64("user_id", user.ID),
					slog.String("entry_url", entry.URL),
					slog.Int64("feed_id", feed.ID),
					slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
					slog.Any("error", scraperErr),
				)
			} else if !isEmptyContent(extractedContent) {
				// We replace the entry content only if the scraper doesn't return any error.
				entry.Content = minifyContent(extractedContent)
				contentExtractedSuccessfully = true
			}
		}

		rewrite.ApplyContentRewriteRules(entry, feed.RewriteRules)

		// Re-run filters only when extracted content replaced entry.Content.
		if contentExtractedSuccessfully && filter.IsBlockedEntry(blockRules, allowRules, feed, entry) {
			slog.Debug("Entry is blocked by filter rules",
				slog.Int64("user_id", user.ID),
				slog.String("entry_url", entry.URL),
				slog.String("entry_hash", entry.Hash),
				slog.String("entry_title", entry.Title),
				slog.Int64("feed_id", feed.ID),
				slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
				slog.String("filter_stage", "after_scrape"),
			)
			continue
		}

		if webpageBaseURL == "" {
			webpageBaseURL = entry.URL
		}

		// The sanitizer should always run at the end of the process to make sure unsafe HTML is filtered out.
		entry.Content = sanitizer.SanitizeHTML(webpageBaseURL, entry.Content, &sanitizer.SanitizerOptions{OpenLinksInNewTab: user.OpenExternalLinksInNewTab})

		updateEntryReadingTime(store, feed, entry, entryIsNew, user)

		filteredEntries = append(filteredEntries, entry)
	}

	if user.ShowReadingTime && shouldFetchYouTubeWatchTimeInBulk() {
		fetchYouTubeWatchTimeInBulk(filteredEntries)
	}

	feed.Entries = filteredEntries
}

// Readability can wrap empty paragraphs in nested divs. Keep other markup, including images.
var emptyContentPattern = regexp.MustCompile(`^([\s\p{Z}]|</?(p|div)>)*$`)

func isEmptyContent(content string) bool {
	return emptyContentPattern.MatchString(content)
}

// ProcessEntryWebPage downloads the entry web page and applies rewrite rules.
func ProcessEntryWebPage(feed *model.Feed, entry *model.Entry, user *model.User) error {
	// Apply rules to a copy so a failed attempt cannot change the saved entry.
	document := *entry
	if entry.ContentURL != "" {
		document.URL = entry.ContentURL
	}
	err := processEntryWebPage(feed, &document, user)
	if err != nil && entry.ContentURL != "" {
		document = *entry
		document.ContentURL = ""
		err = processEntryWebPage(feed, &document, user)
	}
	if err != nil {
		return err
	}
	entry.Title, entry.Content, entry.ReadingTime = document.Title, document.Content, document.ReadingTime
	return nil
}

func processEntryWebPage(feed *model.Feed, entry *model.Entry, user *model.User) error {
	startTime := time.Now()
	entry.URL = rewrite.RewriteEntryURL(feed, entry)
	if entry.ContentURL != "" && !urllib.IsValidContentURL(entry.URL) {
		return errors.New("invalid external content URL")
	}

	requestBuilder := fetcher.NewRequestBuilder().
		WithUserAgent(feed.UserAgent, config.Opts.HTTPClientUserAgent()).
		WithCookie(feed.Cookie, feed.FeedURL).
		WithTimeout(config.Opts.HTTPClientTimeout()).
		WithProxyRotator(proxyrotator.ProxyRotatorInstance).
		WithCustomFeedProxyURL(feed.ProxyURL).
		WithCustomApplicationProxyURL(config.Opts.HTTPClientProxyURL()).
		UseCustomApplicationProxyURL(feed.FetchViaProxy).
		IgnoreTLSErrors(feed.AllowSelfSignedCertificates).
		DisableHTTP2(feed.DisableHTTP2)

	webpageBaseURL, extractedContent, scraperErr := scraper.ScrapeWebsite(
		requestBuilder,
		entry.URL,
		feed.ScraperRules,
	)

	if scraperErr == nil && isEmptyContent(extractedContent) {
		scraperErr = errors.New("no content extracted from web page")
	}

	if config.Opts.HasMetricsCollector() {
		status := metric.StatusSuccess
		if scraperErr != nil {
			status = metric.StatusError
		}
		metric.ScraperRequestDuration.WithLabelValues(status).Observe(time.Since(startTime).Seconds())
	}

	if scraperErr != nil {
		return scraperErr
	}

	entry.Content = minifyContent(extractedContent)
	if user.ShowReadingTime {
		entry.ReadingTime = readingtime.EstimateReadingTime(entry.Content, user.DefaultReadingSpeed, user.CJKReadingSpeed)
	}

	rewrite.ApplyContentRewriteRules(entry, entry.Feed.RewriteRules)
	entry.Content = sanitizer.SanitizeHTML(webpageBaseURL, entry.Content, &sanitizer.SanitizerOptions{OpenLinksInNewTab: user.OpenExternalLinksInNewTab})
	if isEmptyContent(entry.Content) {
		return errors.New("empty content after processing")
	}

	return nil
}
