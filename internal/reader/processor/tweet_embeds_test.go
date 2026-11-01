// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	tweetPhotosJSON = `{"mediaDetails": [
		{"type": "photo", "url": "https://t.co/media", "media_url_https": "https://pbs.twimg.com/one.png", "ext_alt_text": "A \"quoted\" alt", "original_info": {"width": 160, "height": 90}},
		{"type": "photo", "url": "https://t.co/media", "media_url_https": "https://pbs.twimg.com/two.jpg"}
	]}`
	tweetVideoJSON = `{"mediaDetails": [{
		"type": "video", "url": "https://t.co/media", "media_url_https": "https://pbs.twimg.com/poster.jpg",
		"video_info": {"variants": [
			{"content_type": "application/x-mpegURL", "url": "https://video.twimg.com/playlist.m3u8"},
			{"bitrate": 632000, "content_type": "video/mp4", "url": "https://video.twimg.com/low.mp4"},
			{"bitrate": 2176000, "content_type": "video/mp4", "url": "https://video.twimg.com/high.mp4"},
			{"bitrate": 950000, "content_type": "video/mp4", "url": "https://video.twimg.com/mid.mp4"}
		]}
	}]}`
	tweetLinksJSON = `{"entities": {"urls": [
		{"url": "https://t.co/one", "expanded_url": "https://example.org/one", "display_url": "example.org/one"},
		{"url": "https://t.co/two", "expanded_url": "https://example.org/?a=1&b=2", "display_url": "example.org/?a=1&…"}
	]}}`

	tweetPhotosHTML = `<figure><img src="https://pbs.twimg.com/one.png" alt="A &#34;quoted&#34; alt" width="160" height="90"/></figure><figure><img src="https://pbs.twimg.com/two.jpg" alt=""/></figure>`
	tweetVideoHTML  = `<figure><video src="https://video.twimg.com/high.mp4" poster="https://pbs.twimg.com/poster.jpg"></video></figure>`
)

// newTestTweetExpander uses a server that responds to each tweet ID with the given body,
// or with a 404, and also returns the number of requests received.
func newTestTweetExpander(t *testing.T, tweets map[string]string) (*tweetExpander, *int) {
	t.Helper()
	configureYouTubeAPIOptions(t, "")

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if origin := r.Header.Get("Origin"); origin != "https://platform.twitter.com" {
			t.Errorf(`Unexpected Origin header: %q`, origin)
		}
		body, found := tweets[r.URL.Query().Get("id")]
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return &tweetExpander{apiURL: server.URL}, &requests
}

func TestExpandTweets(t *testing.T) {
	const tweetURL = `<a href="https://twitter.com/user/status/1?ref_src=twsrc%5Etfw">Date</a>`

	scenarios := []struct {
		name, tweet, input, expected string
	}{
		{
			"video", tweetVideoJSON,
			`<blockquote><p>Text <a href="https://t.co/media">pic.twitter.com/media</a></p>` + tweetURL + `</blockquote>`,
			`<blockquote><p>Text </p>` + tweetURL + tweetVideoHTML + `</blockquote>`,
		},
		{
			"photos with bare media URL", tweetPhotosJSON,
			`<blockquote><p>Text https://t.co/media</p>` + tweetURL + `</blockquote>`,
			`<blockquote><p>Text </p>` + tweetURL + tweetPhotosHTML + `</blockquote>`,
		},
		{
			"nested blockquote", tweetPhotosJSON,
			`<blockquote><p>Quote</p><blockquote><p>Text</p>` + tweetURL + `</blockquote></blockquote>`,
			`<blockquote><p>Quote</p><blockquote><p>Text</p>` + tweetURL + tweetPhotosHTML + `</blockquote></blockquote>`,
		},
		{
			"short links", tweetLinksJSON,
			`<blockquote><p><a href="https://t.co/one">https://t.co/one</a> &amp; https://t.co/two <a href="https://example.org/">https://t.co/one</a> https://t.co/other</p>` + tweetURL + `</blockquote>`,
			`<blockquote><p><a href="https://example.org/one">example.org/one</a> &amp; <a href="https://example.org/?a=1&amp;b=2">example.org/?a=1&amp;…</a> <a href="https://example.org/">https://t.co/one</a> https://t.co/other</p>` + tweetURL + `</blockquote>`,
		},
		{
			"tombstone", `{"__typename": "TweetTombstone"}`,
			`<blockquote><p>Text</p>` + tweetURL + `</blockquote>`,
			`<blockquote><p>Text</p>` + tweetURL + `</blockquote>`,
		},
	}

	for _, tc := range scenarios {
		t.Run(tc.name, func(t *testing.T) {
			expander, _ := newTestTweetExpander(t, map[string]string{"1": tc.tweet})
			if output := expander.expand(tc.input); output != tc.expected {
				t.Errorf("Unexpected output:\ngot:  %s\nwant: %s", output, tc.expected)
			}
		})
	}
}

func TestExpandTweetsIgnoresOtherContent(t *testing.T) {
	expander, requests := newTestTweetExpander(t, nil)

	for _, input := range []string{
		`<blockquote><p>Quote with a link to <a href="https://example.org/status/1">a status page</a></blockquote>`,
		`<blockquote><a href="https://x.com/user/status/1">Tweet</a> <a href="https://example.org/">site</a></blockquote>`,
		`<p><a href="https://x.com/user/status/1">Tweet</a></p><blockquote>/status</blockquote>`,
	} {
		if hasTweetEmbed(input) {
			t.Errorf(`Unexpected tweet embed in %s`, input)
		}
		if output := expander.expand(input); output != input {
			t.Errorf(`Expected the content to be unchanged, got %s`, output)
		}
	}

	if *requests != 0 {
		t.Errorf(`Expected no requests, got %d`, *requests)
	}
}

func TestExpandTweetsContinuesAfterMissingTweet(t *testing.T) {
	expander, _ := newTestTweetExpander(t, map[string]string{"2": tweetVideoJSON})

	input := `<blockquote><a href="https://x.com/user/status/1">One</a></blockquote><blockquote><a href="https://x.com/user/status/2">Two</a></blockquote>`
	expected := `<blockquote><a href="https://x.com/user/status/1">One</a></blockquote><blockquote><a href="https://x.com/user/status/2">Two</a>` + tweetVideoHTML + `</blockquote>`

	if output := expander.expand(input); output != expected {
		t.Errorf("Unexpected output:\ngot:  %s\nwant: %s", output, expected)
	}
}

func TestExpandTweetsStopsAfterFailure(t *testing.T) {
	expander, requests := newTestTweetExpander(t, map[string]string{"1": "invalid"})

	input := `<blockquote><a href="https://x.com/user/status/1">One</a></blockquote><blockquote><a href="https://x.com/user/status/2">Two</a></blockquote>`
	for range 2 {
		if output := expander.expand(input); output != input {
			t.Errorf(`Expected the content to be unchanged, got %s`, output)
		}
	}

	if *requests != 1 {
		t.Errorf(`Expected 1 request, got %d`, *requests)
	}
}
