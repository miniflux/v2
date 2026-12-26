// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package form // import "miniflux.app/v2/internal/ui/form"

import (
	"net/http"
	"strconv"

	"miniflux.app/v2/internal/locale"
	"miniflux.app/v2/internal/reader/fetcher"
	"miniflux.app/v2/internal/urllib"
	"miniflux.app/v2/internal/validator"
)

// SubscriptionForm represents the subscription form.
type SubscriptionForm struct {
	CategoryID                  int64
	URL                         string
	WebsiteURL                  string // URL submitted before choosing a feed.
	UserAgent                   string
	Cookie                      string
	Username                    string
	Password                    string
	ScraperRules                string
	RewriteRules                string
	UrlRewriteRules             string
	BlocklistRules              string
	KeeplistRules               string
	BlockFilterEntryRules       string
	KeepFilterEntryRules        string
	ProxyURL                    string
	DisableHTTP2                bool
	Crawler                     bool
	IgnoreEntryUpdates          bool
	FetchViaProxy               bool
	AllowSelfSignedCertificates bool
}

// Validate makes sure the form values locale.are valid.
func (s *SubscriptionForm) Validate() *locale.LocalizedError {
	if s.URL == "" || s.CategoryID == 0 {
		return locale.NewLocalizedError("error.feed_mandatory_fields")
	}

	if !urllib.IsAbsoluteURL(s.URL) {
		return locale.NewLocalizedError("error.invalid_feed_url")
	}

	if !validator.IsValidRegex(s.BlocklistRules) {
		return locale.NewLocalizedError("error.feed_invalid_blocklist_rule")
	}

	if !validator.IsValidRegex(s.KeeplistRules) {
		return locale.NewLocalizedError("error.feed_invalid_keeplist_rule")
	}

	if !validator.IsValidURLRewriteRules(s.UrlRewriteRules) {
		return locale.NewLocalizedError("error.feed_invalid_urlrewrite_rule")
	}

	if err := validator.IsValidRewriteRules(s.RewriteRules); err != nil {
		return err
	}

	if err := validator.IsValidScraperRules(s.ScraperRules); err != nil {
		return err
	}

	if s.ProxyURL != "" && !urllib.IsValidProxyURL(s.ProxyURL) {
		return locale.NewLocalizedError("error.invalid_feed_proxy_url")
	}

	if s.BlockFilterEntryRules != "" {
		if err := validator.IsValidFilterRules(s.BlockFilterEntryRules, "block"); err != nil {
			return err
		}
	}

	if s.KeepFilterEntryRules != "" {
		if err := validator.IsValidFilterRules(s.KeepFilterEntryRules, "keep"); err != nil {
			return err
		}
	}

	return nil
}

// CredentialsFor returns the credentials to use for a feed found from the
// submitted URL. They are empty when the feed is on another website.
func (s *SubscriptionForm) CredentialsFor(feedURL string) (cookie, username, password string) {
	websiteURL := s.WebsiteURL
	if websiteURL == "" {
		websiteURL = s.URL
	}

	if !fetcher.IsSameSiteURL(feedURL, websiteURL) {
		return "", "", ""
	}
	return s.Cookie, s.Username, s.Password
}

// NewSubscriptionForm returns a new SubscriptionForm.
func NewSubscriptionForm(r *http.Request) *SubscriptionForm {
	categoryID, err := strconv.Atoi(r.FormValue("category_id"))
	if err != nil {
		categoryID = 0
	}

	return &SubscriptionForm{
		URL:                         r.FormValue("url"),
		WebsiteURL:                  r.FormValue("website_url"),
		CategoryID:                  int64(categoryID),
		Crawler:                     r.FormValue("crawler") == "1",
		IgnoreEntryUpdates:          r.FormValue("ignore_entry_updates") == "1",
		AllowSelfSignedCertificates: r.FormValue("allow_self_signed_certificates") == "1",
		FetchViaProxy:               r.FormValue("fetch_via_proxy") == "1",
		UserAgent:                   r.FormValue("user_agent"),
		Cookie:                      r.FormValue("cookie"),
		Username:                    r.FormValue("feed_username"),
		Password:                    r.FormValue("feed_password"),
		ScraperRules:                r.FormValue("scraper_rules"),
		RewriteRules:                r.FormValue("rewrite_rules"),
		UrlRewriteRules:             r.FormValue("urlrewrite_rules"),
		BlocklistRules:              r.FormValue("blocklist_rules"),
		KeeplistRules:               r.FormValue("keeplist_rules"),
		KeepFilterEntryRules:        r.FormValue("keep_filter_entry_rules"),
		BlockFilterEntryRules:       r.FormValue("block_filter_entry_rules"),
		DisableHTTP2:                r.FormValue("disable_http2") == "1",
		ProxyURL:                    r.FormValue("proxy_url"),
	}
}
