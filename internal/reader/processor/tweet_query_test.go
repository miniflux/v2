// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import "testing"

// The expected values were generated with the JavaScript implementation.
func TestTweetQuery(t *testing.T) {
	scenarios := map[string]string{
		"20":                  "04bfdv=268jflo5t1gs&cs3zr6=p84s16ahxl7f&fakayn=21k8d1xsh8oz&id=20&j1ghe1=l489jzjbkh2l&pyx60j=68a70akmheav&token=6dq1a2xwd93&vntql1=2f8yq440qrk8&ze8mfk=k88uky2gg23",
		"2116296999297548615": "6jxsnc=7q3bs89puycy&7pt0y6=2tnv895kki6n&cx723g=n6f8wq051wgg&id=2116296999297548615&l8702c=7g5ydxr8x17y&token=54ojjv57bwz&ur55lv=491e8630tkdr",
		"2137604807091265838": "c33bk1=8cw87m2bop4x&erprx8=azp7w8ujcuxa&fl6i09=1b84gk7aomh9&id=2137604807091265838&token=56jheow5evg&v9vx7g=1688j3z2n4y5&vk8dw9=2vinsi8ev6xm",
	}

	for tweetID, expected := range scenarios {
		if result := tweetQuery(tweetID).Encode(); result != expected {
			t.Errorf(`Unexpected query for tweet %s, got %q instead of %q`, tweetID, result, expected)
		}
	}
}
