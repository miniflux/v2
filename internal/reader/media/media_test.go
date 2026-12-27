// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package media // import "miniflux.app/v2/internal/reader/media"

import "testing"

func TestContentMimeType(t *testing.T) {
	scenarios := []struct {
		inputType, inputMedium, expectedMimeType string
	}{
		{"image/png", "image", "image/png"},
		{"", "image", "image/*"},
		{"", "video", "video/*"},
		{"", "audio", "audio/*"},
		{"", "", "application/octet-stream"},
	}

	for _, scenario := range scenarios {
		content := &Content{Type: scenario.inputType, Medium: scenario.inputMedium}
		result := content.MimeType()
		if result != scenario.expectedMimeType {
			t.Errorf(`Unexpected mime type, got %q instead of %q for type=%q medium=%q`,
				result,
				scenario.expectedMimeType,
				scenario.inputType,
				scenario.inputMedium,
			)
		}
	}
}

func TestContentSize(t *testing.T) {
	scenarios := []struct {
		inputSize    string
		expectedSize int64
	}{
		{"", 0},
		{"123", int64(123)},
	}

	for _, scenario := range scenarios {
		content := &Content{FileSize: scenario.inputSize}
		result := content.Size()
		if result != scenario.expectedSize {
			t.Errorf(`Unexpected size, got %d instead of %d for %q`,
				result,
				scenario.expectedSize,
				scenario.inputSize,
			)
		}
	}
}

func TestPeerLinkType(t *testing.T) {
	scenarios := []struct {
		inputType        string
		expectedMimeType string
	}{
		{"", "application/octet-stream"},
		{"application/x-bittorrent", "application/x-bittorrent"},
	}

	for _, scenario := range scenarios {
		peerLink := &PeerLink{Type: scenario.inputType}
		result := peerLink.MimeType()
		if result != scenario.expectedMimeType {
			t.Errorf(`Unexpected mime type, got %q instead of %q for %q`,
				result,
				scenario.expectedMimeType,
				scenario.inputType,
			)
		}
	}
}

func TestDescription(t *testing.T) {
	scenarios := []struct {
		inputType           string
		inputContent        string
		expectedDescription string
	}{
		{"", "", ""},
		{"html", "a <b>c</b>", "a <b>c</b>"},
		{"plain", "a\nhttp://www.example.org/", `a<br><a href="http://www.example.org/">http://www.example.org/</a>`},
		{"plain", "Link: https://example.com/path\n\nAnother: https://example.org",
			`Link: <a href="https://example.com/path">https://example.com/path</a><br><br>Another: <a href="https://example.org">https://example.org</a>`},
		{"plain", `See https://example.org/path.`, `See <a href="https://example.org/path">https://example.org/path</a>.`},
		{"plain", `Made with Example (https://example.org), thanks`, `Made with Example (<a href="https://example.org">https://example.org</a>), thanks`},
		{"plain", `https://example.org/item-(new)`, `<a href="https://example.org/item-(new)">https://example.org/item-(new)</a>`},
		{"plain", `(https://example.org/item_(new))`, `(<a href="https://example.org/item_(new)">https://example.org/item_(new)</a>)`},
		{"plain", `https://example.org/search?q=(a(b))&page=2`, `<a href="https://example.org/search?q=(a(b))&amp;page=2">https://example.org/search?q=(a(b))&amp;page=2</a>`},
		{"plain", `(see https://example.org/search?q=(a(b))&page=2).`, `(see <a href="https://example.org/search?q=(a(b))&amp;page=2">https://example.org/search?q=(a(b))&amp;page=2</a>).`},
		{"plain", `https://example.org/a,b;c:d!e.html`, `<a href="https://example.org/a,b;c:d!e.html">https://example.org/a,b;c:d!e.html</a>`},
		{"plain", `Read "https://example.org/a?b=c"`, `Read "<a href="https://example.org/a?b=c">https://example.org/a?b=c</a>"`},
		{"plain", `Today's sponsor <b>`, `Today's sponsor &lt;b&gt;`},
		{"plain", `https://example.org/café/`, `<a href="https://example.org/café/">https://example.org/café/</a>`},
		{"plain", "When to use the <style> tag.\nThen Q&A", `When to use the &lt;style&gt; tag.<br>Then Q&amp;A`},
		{"plain", `<https://example.org/?a=1&b=2>`, `&lt;<a href="https://example.org/?a=1&amp;b=2">https://example.org/?a=1&amp;b=2</a>&gt;`},
	}

	for _, scenario := range scenarios {
		desc := &Description{Type: scenario.inputType, Description: scenario.inputContent}
		result := desc.HTML()
		if result != scenario.expectedDescription {
			t.Errorf(`Unexpected description, got %q instead of %q for %q`,
				result,
				scenario.expectedDescription,
				scenario.inputType,
			)
		}
	}
}

func TestFirstDescription(t *testing.T) {
	var descList DescriptionList
	descList = append(descList, Description{})
	descList = append(descList, Description{Description: "Something"})

	if descList.First() != "Something" {
		t.Errorf(`Unexpected description`)
	}
}
