// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package validator // import "miniflux.app/v2/internal/validator"

import (
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestValidateFeedModificationProxyURL(t *testing.T) {
	tests := []struct {
		name     string
		proxyURL string
		wantErr  bool
	}{
		{
			name:     "empty proxy URL",
			proxyURL: "",
			wantErr:  false,
		},
		{
			name:     "valid proxy URL",
			proxyURL: "http://127.0.0.1:3128",
			wantErr:  false,
		},
		{
			name:     "invalid proxy URL",
			proxyURL: "example.org",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := &model.FeedModificationRequest{ProxyURL: &tc.proxyURL}
			if err := ValidateFeedModification(nil, 0, 0, request); (err != nil) != tc.wantErr {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestValidateFeedSettings(t *testing.T) {
	tests := []struct {
		name    string
		request model.FeedCreationRequest
		wantErr bool
	}{
		{
			name:    "empty settings",
			request: model.FeedCreationRequest{},
			wantErr: false,
		},
		{
			name:    "valid settings",
			request: model.FeedCreationRequest{BlocklistRules: "(?i)sponsored", KeepFilterEntryRules: "EntryTitle=Go", ScraperRules: "article", ProxyURL: "socks5://127.0.0.1:1080"},
			wantErr: false,
		},
		{
			name:    "invalid blocklist regex",
			request: model.FeedCreationRequest{BlocklistRules: "["},
			wantErr: true,
		},
		{
			name:    "invalid keeplist regex",
			request: model.FeedCreationRequest{KeeplistRules: "["},
			wantErr: true,
		},
		{
			name:    "invalid URL rewrite rules",
			request: model.FeedCreationRequest{UrlRewriteRules: "invalid"},
			wantErr: true,
		},
		{
			name:    "invalid block filter rules",
			request: model.FeedCreationRequest{BlockFilterEntryRules: "Title=foo"},
			wantErr: true,
		},
		{
			name:    "invalid keep filter rules",
			request: model.FeedCreationRequest{KeepFilterEntryRules: "EntryTitle=["},
			wantErr: true,
		},
		{
			name:    "invalid rewrite rules",
			request: model.FeedCreationRequest{RewriteRules: "unknown_rule"},
			wantErr: true,
		},
		{
			name:    "invalid scraper rules",
			request: model.FeedCreationRequest{ScraperRules: "div["},
			wantErr: true,
		},
		{
			name:    "invalid proxy URL",
			request: model.FeedCreationRequest{ProxyURL: "example.org"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateFeedSettings(&tc.request); (err != nil) != tc.wantErr {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}
