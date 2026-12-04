// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package opml // import "miniflux.app/v2/internal/reader/opml"

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"miniflux.app/v2/internal/reader/encoding"
)

// ErrInvalidDocument is returned when the OPML document cannot be parsed.
var ErrInvalidDocument = errors.New("opml: invalid document")

// parse reads an OPML file and returns a list of subscription.
func parse(data io.Reader) ([]subcription, error) {
	opmlDocument := &opmlDocument{}
	decoder := xml.NewDecoder(data)
	decoder.Entity = xml.HTMLEntity
	decoder.Strict = false
	decoder.CharsetReader = encoding.CharsetReader

	if err := decoder.Decode(opmlDocument); err != nil {
		// The decoder reaches the end of the input without finding the root element, e.g. for an empty body.
		if errors.Is(err, io.EOF) {
			err = errors.New("no opml element found")
		}
		return nil, fmt.Errorf("%w: %w", ErrInvalidDocument, err)
	}

	return getSubscriptionsFromOutlines(opmlDocument.Outlines, ""), nil
}

func getSubscriptionsFromOutlines(outlines opmlOutlineCollection, category string) []subcription {
	subscriptions := make([]subcription, 0, len(outlines))

	for _, outline := range outlines {
		if outline.IsSubscription() {
			subscriptions = append(subscriptions, subcription{
				Title:        outline.GetTitle(),
				FeedURL:      outline.FeedURL,
				SiteURL:      outline.GetSiteURL(),
				Description:  outline.Description,
				CategoryName: category,

				ScraperRules:                outline.ScraperRules,
				RewriteRules:                outline.RewriteRules,
				UrlRewriteRules:             outline.UrlRewriteRules,
				BlocklistRules:              outline.BlocklistRules,
				KeeplistRules:               outline.KeeplistRules,
				BlockFilterEntryRules:       outline.BlockFilterEntryRules,
				KeepFilterEntryRules:        outline.KeepFilterEntryRules,
				UserAgent:                   outline.UserAgent,
				Crawler:                     outline.Crawler,
				IgnoreHTTPCache:             outline.IgnoreHTTPCache,
				FetchViaProxy:               outline.FetchViaProxy,
				Disabled:                    outline.Disabled,
				NoMediaPlayer:               outline.NoMediaPlayer,
				HideGlobally:                outline.HideGlobally,
				AllowSelfSignedCertificates: outline.AllowSelfSignedCertificates,
				DisableHTTP2:                outline.DisableHTTP2,
				IgnoreEntryUpdates:          outline.IgnoreEntryUpdates,
			})
		} else if outline.Outlines.HasChildren() {
			subscriptions = append(subscriptions, getSubscriptionsFromOutlines(outline.Outlines, outline.GetTitle())...)
		}
	}
	return subscriptions
}
