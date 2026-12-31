// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/proxyrotator"
	"miniflux.app/v2/internal/reader/fetcher"

	"github.com/PuerkitoBio/goquery"
	nethtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// tweetAPIURL is the unauthenticated endpoint used by X's embed widget.
const tweetAPIURL = "https://cdn.syndication.twimg.com/tweet-result"

var (
	tweetURLRegex      = regexp.MustCompile(`^https?://(?:www\.|mobile\.)?(?:twitter|x)\.com/[A-Za-z0-9_]+/status(?:es)?/(\d+)`)
	tweetShortURLRegex = regexp.MustCompile(`https://t\.co/[A-Za-z0-9]+`)
)

type tweet struct {
	Media    []tweetMedia `json:"mediaDetails"`
	Entities struct {
		URLs []tweetLink `json:"urls"`
	} `json:"entities"`
}

type tweetLink struct {
	ShortURL    string `json:"url"`
	ExpandedURL string `json:"expanded_url"`
	DisplayURL  string `json:"display_url"`
}

type tweetMedia struct {
	Type         string `json:"type"`
	ShortURL     string `json:"url"`
	ImageURL     string `json:"media_url_https"`
	AltText      string `json:"ext_alt_text"`
	OriginalInfo struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"original_info"`
	VideoInfo struct {
		Variants []struct {
			Bitrate     int    `json:"bitrate"`
			ContentType string `json:"content_type"`
			URL         string `json:"url"`
		} `json:"variants"`
	} `json:"video_info"`
}

// tweetExpander adds the media of embedded tweets to the entries of one feed refresh.
// It stops fetching tweets after a failed request, so that an endpoint that is down
// delays the refresh by one timeout at most.
type tweetExpander struct {
	apiURL string
	failed bool
}

// expand appends photos and videos to the embedded tweets, and replaces their t.co
// links with the URLs they point to. The output must be sanitized.
func (t *tweetExpander) expand(entryContent string) string {
	doc, embeds := findTweetEmbeds(entryContent)
	if embeds == nil {
		return entryContent
	}

	modified := false
	embeds.Each(func(_ int, blockquote *goquery.Selection) {
		if t.failed {
			return
		}

		tweetID := embeddedTweetID(blockquote)
		tweet, err := fetchTweet(t.apiURL, tweetID)
		if err != nil {
			slog.Warn("Unable to fetch tweet", slog.String("tweet_id", tweetID), slog.Any("error", err))
			t.failed = true
			return
		}
		if tweet == nil {
			return
		}

		links := make(map[string]tweetLink)
		for _, link := range tweet.Entities.URLs {
			links[link.ShortURL] = link
		}

		var mediaNodes []*nethtml.Node
		for _, media := range tweet.Media {
			if node := media.node(); node != nil {
				mediaNodes = append(mediaNodes, node)
				// The link to the media is redundant once the media is shown.
				links[media.ShortURL] = tweetLink{}
			}
		}

		replaceTweetShortLinks(blockquote, links)
		blockquote.AppendNodes(mediaNodes...)
		modified = true
	})

	if !modified {
		return entryContent
	}

	output, _ := doc.FindMatcher(goquery.Single("body")).Html()
	return output
}

func hasTweetEmbed(entryContent string) bool {
	_, embeds := findTweetEmbeds(entryContent)
	return embeds != nil
}

// findTweetEmbeds returns the parsed content and its embedded tweets, or nil if there are none.
func findTweetEmbeds(entryContent string) (*goquery.Document, *goquery.Selection) {
	if !strings.Contains(entryContent, "/status") {
		return nil, nil
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(entryContent))
	if err != nil {
		return nil, nil
	}

	embeds := doc.Find("blockquote").FilterFunction(func(_ int, blockquote *goquery.Selection) bool {
		return embeddedTweetID(blockquote) != ""
	})
	if embeds.Length() == 0 {
		return nil, nil
	}
	return doc, embeds
}

// embeddedTweetID returns the tweet ID if the last link of the blockquote points to a
// tweet, which is how X's embed code ends. The link must not be in a nested blockquote.
func embeddedTweetID(blockquote *goquery.Selection) string {
	link := blockquote.Find("a[href]").Last()
	if !link.Closest("blockquote").IsSelection(blockquote) {
		return ""
	}

	matches := tweetURLRegex.FindStringSubmatch(link.AttrOr("href", ""))
	if matches == nil {
		return ""
	}
	return matches[1]
}

// replaceTweetShortLinks replaces the t.co URLs of the tweet, which are either links or bare text.
func replaceTweetShortLinks(blockquote *goquery.Selection, links map[string]tweetLink) {
	blockquote.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		if link, found := links[a.AttrOr("href", "")]; found {
			a.ReplaceWithNodes(link.nodes()...)
		}
	})

	blockquote.Find("*").AddSelection(blockquote).Contents().Each(func(_ int, s *goquery.Selection) {
		if s.Get(0).Type != nethtml.TextNode || s.Closest("a").Length() > 0 {
			return
		}

		var nodes []*nethtml.Node
		text := s.Get(0).Data
		end := 0
		for _, match := range tweetShortURLRegex.FindAllStringIndex(text, -1) {
			if link, found := links[text[match[0]:match[1]]]; found {
				nodes = append(nodes, newTextNode(text[end:match[0]]))
				nodes = append(nodes, link.nodes()...)
				end = match[1]
			}
		}
		if end > 0 {
			s.ReplaceWithNodes(append(nodes, newTextNode(text[end:]))...)
		}
	})
}

func (l tweetLink) nodes() []*nethtml.Node {
	if l.ExpandedURL == "" {
		return nil
	}
	return []*nethtml.Node{newElementNode("a", []nethtml.Attribute{{Key: "href", Val: l.ExpandedURL}}, newTextNode(l.DisplayURL))}
}

func (m tweetMedia) node() *nethtml.Node {
	switch m.Type {
	case "photo":
		attributes := []nethtml.Attribute{{Key: "src", Val: m.ImageURL}, {Key: "alt", Val: m.AltText}}
		if m.OriginalInfo.Width > 0 && m.OriginalInfo.Height > 0 {
			attributes = append(attributes,
				nethtml.Attribute{Key: "width", Val: strconv.Itoa(m.OriginalInfo.Width)},
				nethtml.Attribute{Key: "height", Val: strconv.Itoa(m.OriginalInfo.Height)},
			)
		}
		return newElementNode("figure", nil, newElementNode("img", attributes))
	case "video", "animated_gif":
		videoURL := ""
		bestBitrate := -1
		for _, variant := range m.VideoInfo.Variants {
			if variant.ContentType == "video/mp4" && variant.Bitrate > bestBitrate {
				videoURL = variant.URL
				bestBitrate = variant.Bitrate
			}
		}
		if videoURL == "" {
			return nil
		}
		// No width and height: the stylesheets don't set "height: auto" on videos.
		return newElementNode("figure", nil, newElementNode("video", []nethtml.Attribute{
			{Key: "src", Val: videoURL},
			{Key: "poster", Val: m.ImageURL},
		}))
	}
	return nil
}

func newElementNode(tagName string, attributes []nethtml.Attribute, children ...*nethtml.Node) *nethtml.Node {
	element := &nethtml.Node{
		Type:     nethtml.ElementNode,
		Data:     tagName,
		DataAtom: atom.Lookup([]byte(tagName)),
		Attr:     attributes,
	}
	for _, child := range children {
		element.AppendChild(child)
	}
	return element
}

func newTextNode(text string) *nethtml.Node {
	return &nethtml.Node{Type: nethtml.TextNode, Data: text}
}

// fetchTweet returns nil without an error if the tweet is deleted or protected.
func fetchTweet(apiURL, tweetID string) (*tweet, error) {
	response, err := fetcher.NewRequestBuilder().
		WithHeader("Origin", "https://platform.twitter.com").
		WithTimeout(config.Opts.HTTPClientTimeout()).
		WithProxyRotator(proxyrotator.ProxyRotatorInstance).
		ExecuteRequest(apiURL + "?" + tweetQuery(tweetID).Encode())

	responseHandler := fetcher.NewResponseHandler(response, err)
	defer responseHandler.Close()

	if err == nil && response.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	if localizedError := responseHandler.LocalizedError(); localizedError != nil {
		return nil, localizedError.Error()
	}

	// Unavailable tweets can also be a "TweetTombstone", which has no media and no links.
	var result tweet
	if err := json.NewDecoder(responseHandler.Body(config.Opts.HTTPClientMaxBodySize())).Decode(&result); err != nil {
		return nil, fmt.Errorf("tweet: unable to decode JSON: %v", err)
	}
	return &result, nil
}
