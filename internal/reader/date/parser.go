// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package date // import "miniflux.app/v2/internal/reader/date"

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Parse parses a date found in a feed: a Unix timestamp, or a date in one of the
// many formats listed in layouts, possibly with localized names.
func Parse(rawInput string) (time.Time, error) {
	input := strings.TrimSpace(rawInput)
	if input == "" {
		return time.Time{}, errors.New(`date parser: empty value`)
	}

	if timestamp, err := strconv.ParseInt(input, 10, 64); err == nil {
		return parseUnixTimestamp(timestamp), nil
	}

	value, wallClockLocation := replaceIANATimezone(stripComment(input))
	value = padShortOffset(normalizeRFC3339Separators(replacer.Replace(value)))

	parsed, ok := parseLayouts(value)
	if !ok {
		return time.Time{}, fmt.Errorf(`date parser: failed to parse date "%s"`, input)
	}

	if wallClockLocation != nil {
		parsed = withWallClockIn(parsed, wallClockLocation)
	}

	return checkTimezoneRange(parsed), nil
}

// stripComment removes a trailing comment, such as the time zone name some
// feeds put in parentheses after the offset: RFC 822 allows comments anywhere
// in a date, and no layout accepts them. The comment is only dropped when the
// date already carries a time zone of its own. Otherwise a time zone name in
// the comment is what the date means, so the parentheses are dropped and the
// name is kept.
func stripComment(value string) string {
	if !strings.HasSuffix(value, ")") {
		return value
	}

	index := strings.LastIndexByte(value, '(')
	if index < 1 {
		return value
	}

	date := strings.TrimSpace(value[:index])
	comment := strings.TrimSpace(value[index+1 : len(value)-1])

	if hasTimezone(date) {
		return date
	}

	if hasTimezone(comment) {
		return date + " " + comment
	}

	return value
}

// hasTimezone reports whether a date ends with a time zone: a numeric offset
// such as "+0200", "-07:00" or "-700", or one of the abbreviations that can be
// resolved to a location. Any other short word at the end of a date, such as
// the "PM" of a 12-hour clock, is not a time zone.
func hasTimezone(value string) bool {
	if value == "" {
		return false
	}

	field := value[strings.LastIndexByte(value, ' ')+1:]
	if field == "" {
		return false
	}

	if field[0] == '+' || field[0] == '-' {
		digits := strings.ReplaceAll(field[1:], ":", "")
		if len(digits) < 3 {
			return false
		}

		for _, digit := range digits {
			if digit < '0' || digit > '9' {
				return false
			}
		}

		return true
	}

	switch field {
	case "GMT", "UTC", "UT", "Z":
		return true
	}

	// The abbreviations resolved to a location are the ones timezoneLocation
	// knows, so a name it can place is a time zone here too. Keeping one list
	// stops the two from drifting apart.
	for _, timezone := range timezoneAbbreviations {
		if field == timezone.name {
			return true
		}
	}

	return false
}

// maxUnixSeconds is 9999-12-31T23:59:59Z, the last instant a date can hold.
// A numeric timestamp beyond it cannot be a count of seconds, so it is read as
// milliseconds, which is how some feeds publish their dates.
const maxUnixSeconds = 253402300799

// parseUnixTimestamp reads a numeric timestamp as seconds, or as milliseconds
// when the value is too large to be a count of seconds.
func parseUnixTimestamp(value int64) time.Time {
	if value > maxUnixSeconds {
		return time.UnixMilli(value)
	}

	return time.Unix(value, 0)
}

// parseLayouts parses the value with the first layout that matches it.
func parseLayouts(value string) (time.Time, bool) {
	location := timezoneLocation(value)

	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

// normalizeRFC3339Separators upper-cases the "t" separator and the "z" time zone
// designator of RFC 3339 date-times. RFC 3339 section 5.6 allows them to be
// lower case, but time.Parse only accepts upper case.
func normalizeRFC3339Separators(value string) string {
	if len(value) < 11 || value[4] != '-' || value[7] != '-' || (value[10] != 't' && value[10] != 'T') {
		return value
	}

	value = value[:10] + "T" + value[11:]
	if strings.HasSuffix(value, "z") {
		value = value[:len(value)-1] + "Z"
	}

	return value
}
