// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package filter provides functions to filter entries based on user-defined rules.
//
// There are two types of rules:
//
// Block Rules: Ignore articles that match the regex.
// Keep Rules: Retain only articles that match the regex.
//
// Rules are processed in this order:
//
// 1. User block filter rules
// 2. Feed block filter rules
// 3. User keep filter rules
// 4. Feed keep filter rules
//
// Each rule must be on a separate line.
// Duplicate rules are allowed. For example, having multiple EntryTitle rules is possible.
// The provided regex should use the RE2 syntax.
// EntryDate rules take a date pattern instead of a regex: future, before:YYYY-MM-DD, after:YYYY-MM-DD,
// between:YYYY-MM-DD,YYYY-MM-DD or max-age:<duration> (for example 30d or 12h).
// The order of the rules matters as the processor stops on the first match for both Block and Keep rules.
// Invalid rules are ignored.

package filter // import "miniflux.app/v2/internal/reader/filter"

import (
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"miniflux.app/v2/internal/model"
	"miniflux.app/v2/internal/urllib"
)

type filterRule struct {
	Type  string
	Value string
}

type filterRules []filterRule

const maxCachedRegexes = 1024

var (
	compiledRegexesCache     sync.Map
	compiledRegexesCacheSize atomic.Int64
)

func cachedRegex(pattern string) *regexp.Regexp {
	if v, ok := compiledRegexesCache.Load(pattern); ok {
		return v.(*regexp.Regexp)
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		slog.Warn("Failed on regexp compilation",
			slog.String("regex_pattern", pattern),
			slog.Any("error", err),
		)
	}

	compiledRegexesCache.Store(pattern, re)
	if compiledRegexesCacheSize.Add(1) >= maxCachedRegexes {
		compiledRegexesCache.Clear()
		compiledRegexesCacheSize.Store(0)
	}
	return re
}

func ParseRules(userRules, feedRules string) filterRules {
	rules := make(filterRules, 0)
	for line := range strings.SplitSeq(strings.TrimSpace(userRules), "\n") {
		if valid, filterRule := parseRule(line); valid {
			rules = append(rules, filterRule)
		}
	}
	for line := range strings.SplitSeq(strings.TrimSpace(feedRules), "\n") {
		if valid, filterRule := parseRule(line); valid {
			rules = append(rules, filterRule)
		}
	}
	return rules
}

func parseRule(userDefinedRule string) (bool, filterRule) {
	userDefinedRule = strings.TrimSpace(strings.ReplaceAll(userDefinedRule, "\r\n", ""))
	parts := strings.SplitN(userDefinedRule, "=", 2)
	if len(parts) != 2 {
		return false, filterRule{}
	}
	return true, filterRule{
		Type:  strings.TrimSpace(parts[0]),
		Value: strings.TrimSpace(parts[1]),
	}
}

func IsBlockedEntry(blockRules filterRules, allowRules filterRules, feed *model.Feed, entry *model.Entry) bool {
	if matchesEntryFilterRules(blockRules, feed, entry) {
		return true
	}

	if matches, valid := matchesEntryRegexRules(feed.BlocklistRules, feed, entry); valid && matches {
		return true
	}

	// If allow rules exist, only entries that match them should be retained
	if len(allowRules) > 0 {
		if !matchesEntryFilterRules(allowRules, feed, entry) {
			return true // Block entry if it doesn't match any allow rules
		}
		return false // Allow entry if it matches allow rules
	}

	// If keeplist rules exist, only entries that match them should be retained
	if feed.KeeplistRules != "" {
		if matches, valid := matchesEntryRegexRules(feed.KeeplistRules, feed, entry); valid && !matches {
			return true // Block entry if it doesn't match keeplist rules
		}
		return false // Allow entry if it matches keeplist rules or rule is invalid (ignored)
	}

	return false
}

// matchesEntryRegexRules checks if the entry matches the regex rules defined in the feed or user settings.
// It returns true if the entry matches the regex pattern, and a boolean indicating if the regex is valid.
func matchesEntryRegexRules(regexPattern string, feed *model.Feed, entry *model.Entry) (bool, bool) {
	if regexPattern == "" {
		return false, true // No pattern means rule is valid but doesn't match
	}

	compiledRegex := cachedRegex(regexPattern)
	if compiledRegex == nil {
		return false, false // Invalid regex pattern
	}

	containsMatchingTag := slices.ContainsFunc(entry.Tags, func(tag string) bool {
		return compiledRegex.MatchString(tag)
	})

	if compiledRegex.MatchString(entry.URL) ||
		compiledRegex.MatchString(entry.Title) ||
		compiledRegex.MatchString(entry.Author) ||
		containsMatchingTag {
		slog.Debug("Entry matches regex rule",
			slog.String("entry_url", entry.URL),
			slog.String("entry_title", entry.Title),
			slog.String("entry_author", entry.Author),
			slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
			slog.String("regex_pattern", regexPattern),
		)
		return true, true // Pattern matches and is valid
	}

	return false, true // Pattern is valid but doesn't match
}

func matchesEntryFilterRules(rules filterRules, feed *model.Feed, entry *model.Entry) bool {
	for _, rule := range rules {
		if matchesRule(rule, entry) {
			slog.Debug("Entry matches filter rule",
				slog.String("entry_url", entry.URL),
				slog.String("entry_title", entry.Title),
				slog.String("entry_author", entry.Author),
				slog.String("feed_url", urllib.RedactedURL(feed.FeedURL)),
				slog.String("rule_type", rule.Type),
				slog.String("rule_value", rule.Value),
			)
			return true
		}
	}
	return false
}

func matchesRule(rule filterRule, entry *model.Entry) bool {
	if rule.Type == "EntryDate" {
		return isDateMatchingPattern(rule.Value, entry.Date)
	}

	re := cachedRegex(rule.Value)
	if re == nil {
		return false
	}

	switch rule.Type {
	case "EntryTitle":
		return re.MatchString(entry.Title)
	case "EntryURL":
		return re.MatchString(entry.URL)
	case "EntryCommentsURL":
		return re.MatchString(entry.CommentsURL)
	case "EntryContent":
		return re.MatchString(entry.Content)
	case "EntryAuthor":
		return re.MatchString(entry.Author)
	case "EntryTag":
		return slices.ContainsFunc(entry.Tags, re.MatchString)
	}

	return false
}

// datePattern is a parsed EntryDate rule value.
type datePattern struct {
	kind      string
	date      time.Time
	startDate time.Time
	endDate   time.Time
	maxAge    time.Duration
}

// errInvalidDatePattern is returned when an EntryDate rule value cannot be parsed.
var errInvalidDatePattern = errors.New("filter: invalid date pattern")

func parseDatePattern(pattern string) (datePattern, error) {
	if pattern == "future" {
		return datePattern{kind: pattern}, nil
	}

	ruleType, inputDate, found := strings.Cut(pattern, ":")
	if !found {
		return datePattern{}, errInvalidDatePattern
	}

	switch ruleType {
	case "before", "after":
		targetDate, err := time.Parse("2006-01-02", inputDate)
		if err != nil {
			return datePattern{}, err
		}
		return datePattern{kind: ruleType, date: targetDate}, nil
	case "between":
		dates := strings.Split(inputDate, ",")
		if len(dates) != 2 {
			return datePattern{}, errInvalidDatePattern
		}
		startDate, err := time.Parse("2006-01-02", dates[0])
		if err != nil {
			return datePattern{}, err
		}
		endDate, err := time.Parse("2006-01-02", dates[1])
		if err != nil {
			return datePattern{}, err
		}
		return datePattern{kind: ruleType, startDate: startDate, endDate: endDate}, nil
	case "max-age":
		duration, err := parseDuration(inputDate)
		if err != nil {
			return datePattern{}, err
		}
		return datePattern{kind: ruleType, maxAge: duration}, nil
	}

	return datePattern{}, errInvalidDatePattern
}

func (pattern datePattern) matches(entryDate time.Time) bool {
	switch pattern.kind {
	case "future":
		return entryDate.After(time.Now())
	case "before":
		return entryDate.Before(pattern.date)
	case "after":
		return entryDate.After(pattern.date)
	case "between":
		return entryDate.After(pattern.startDate) && entryDate.Before(pattern.endDate)
	case "max-age":
		return entryDate.Before(time.Now().Add(-pattern.maxAge))
	}
	return false
}

func isDateMatchingPattern(pattern string, entryDate time.Time) bool {
	parsedPattern, err := parseDatePattern(pattern)
	if err != nil {
		return false
	}
	return parsedPattern.matches(entryDate)
}

func containsRegexPattern(pattern string, items []string) bool {
	re := cachedRegex(pattern)
	if re == nil {
		return false
	}
	return slices.ContainsFunc(items, re.MatchString)
}

func parseDuration(duration string) (time.Duration, error) {
	// Handle common duration formats like "30d", "7d", "1h", "1m", etc.
	// Go's time.ParseDuration doesn't support days, so we handle them manually
	if daysStr, ok := strings.CutSuffix(duration, "d"); ok {
		days := 0
		if daysStr != "" {
			var err error
			days, err = strconv.Atoi(daysStr)
			if err != nil {
				return 0, err
			}
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}

	// For other durations (hours, minutes, seconds), use Go's built-in parser
	return time.ParseDuration(duration)
}
