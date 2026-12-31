// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package processor // import "miniflux.app/v2/internal/reader/processor"

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// tweetQuery returns the query parameters that X's embed widget sends for a tweet.
// The endpoint answers 403 unless the token and the extra parameters, whose names
// and values are derived from the tweet ID, are the expected ones.
//
// This is a port of https://github.com/vercel/react-tweet/pull/229 and has to
// give the same results as JavaScript, including for number formatting.
func tweetQuery(tweetID string) url.Values {
	id, _ := strconv.ParseFloat(tweetID, 64)

	query := url.Values{}
	query.Set("id", tweetID)
	query.Set("token", strings.NewReplacer("0", "", ".", "").Replace(formatBase36(id/1e15*math.Pi)))

	seed := uint32(9)
	for _, c := range []byte(tweetID) {
		seed = (seed ^ uint32(c)) * 387420489
	}
	seed ^= seed >> 9

	random := func() float64 {
		seed += 0x6d2b79f5
		h := (seed ^ seed>>15) * (seed | 1)
		h ^= h + (h^h>>7)*(h|61)
		return float64(h^h>>14) / (1 << 32)
	}
	randomByte := func() float64 {
		return math.Floor(random() * 256)
	}
	randomBetween := func(low, high float64) float64 {
		value := randomByte()*(high-low)/255 + low
		return math.Round(value*100) / 100
	}

	for i := 0.0; i < randomBetween(4, 10); i++ {
		name := formatBase36(random())
		name = name[min(2, len(name)):min(8, len(name))]

		digits := []byte(strconv.FormatFloat(id*randomByte(), 'f', -1, 64))
		digits = digits[max(0, len(digits)-int(randomBetween(7, 15))):]
		slices.Reverse(digits)
		number, _ := strconv.ParseFloat(strings.ReplaceAll(string(digits), "0", ""), 64)

		query.Set(name, strings.Replace(formatBase36(number*math.Pi), ".", "8", 1))
	}

	return query
}

// formatBase36 formats a positive number like toString(36) does in V8, with as
// many fractional digits as needed to tell it apart from the next float64.
func formatBase36(value float64) string {
	integer, fraction := math.Modf(value)
	delta := max((math.Nextafter(value, math.Inf(1))-value)/2, math.SmallestNonzeroFloat64)

	var digits []byte
	for fraction >= delta {
		// The conversions prevent fused multiply-add, which rounds differently.
		fraction = float64(fraction * 36)
		delta = float64(delta * 36)
		digit := math.Floor(fraction)
		fraction -= digit
		digits = append(digits, byte(digit))

		if (fraction > 0.5 || (fraction == 0.5 && int(digit)%2 == 1)) && fraction+delta > 1 {
			// Round up and drop the digits that overflow.
			for len(digits) > 0 && digits[len(digits)-1] == 35 {
				digits = digits[:len(digits)-1]
			}
			if len(digits) > 0 {
				digits[len(digits)-1]++
			} else {
				integer++
			}
			break
		}
	}

	output := strconv.FormatInt(int64(integer), 36)
	if len(digits) == 0 {
		return output
	}
	for i, digit := range digits {
		digits[i] = "0123456789abcdefghijklmnopqrstuvwxyz"[digit]
	}
	return output + "." + string(digits)
}
