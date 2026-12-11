// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package telegrambot

import (
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestFormatMessage(t *testing.T) {
	testCases := []struct {
		name      string
		feedTitle string
		entry     *model.Entry
		expected  string
	}{
		{
			name:      "plain text",
			feedTitle: "Feed",
			entry:     &model.Entry{Title: "Entry", URL: "https://example.org/entry"},
			expected:  `<b>Feed</b> - <a href="https://example.org/entry">Entry</a>`,
		},
		{
			name:      "entry title with special characters",
			feedTitle: "Feed",
			entry:     &model.Entry{Title: `Q&A: why <div> is "bad" and 'slow'`, URL: "https://example.org/entry"},
			expected:  `<b>Feed</b> - <a href="https://example.org/entry">Q&amp;A: why &lt;div&gt; is &#34;bad&#34; and &#39;slow&#39;</a>`,
		},
		{
			name:      "feed title with markup",
			feedTitle: "<b>Feed</b>",
			entry:     &model.Entry{Title: "Entry", URL: "https://example.org/entry"},
			expected:  `<b>&lt;b&gt;Feed&lt;/b&gt;</b> - <a href="https://example.org/entry">Entry</a>`,
		},
		{
			name:      "entry URL breaking out of the attribute",
			feedTitle: "Feed",
			entry:     &model.Entry{Title: "Entry", URL: `https://example.org/a?x="><img src=x>`},
			expected:  `<b>Feed</b> - <a href="https://example.org/a?x=&#34;&gt;&lt;img src=x&gt;">Entry</a>`,
		},
		{
			name:      "entry URL with query parameters",
			feedTitle: "Feed",
			entry:     &model.Entry{Title: "Entry", URL: "https://example.org/?a=1&b=2"},
			expected:  `<b>Feed</b> - <a href="https://example.org/?a=1&amp;b=2">Entry</a>`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			feed := &model.Feed{Title: testCase.feedTitle}
			if got := formatMessage(feed, testCase.entry); got != testCase.expected {
				t.Errorf("expected %q, got %q", testCase.expected, got)
			}
		})
	}
}
