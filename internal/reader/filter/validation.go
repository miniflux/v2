// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package filter // import "miniflux.app/v2/internal/reader/filter"

import (
	"regexp"
	"slices"
	"strings"
)

// RuleErrorKind identifies why a filter rule is invalid.
type RuleErrorKind int

const (
	RuleErrUnknownField RuleErrorKind = iota
	RuleErrMissingSeparator
	RuleErrEmptyPattern
	RuleErrInvalidRegex
	RuleErrInvalidDate
)

// RuleError describes an invalid line of filter rules.
type RuleError struct {
	Line int
	Kind RuleErrorKind
}

var fieldNames = []string{"EntryTitle", "EntryURL", "EntryCommentsURL", "EntryContent", "EntryAuthor", "EntryTag", "EntryDate"}

// FieldNames returns the entry fields that filter rules can match.
func FieldNames() []string {
	return slices.Clone(fieldNames)
}

// ValidateRules returns the invalid lines of the filter rules, ignoring blank lines, or nil when they are all valid.
func ValidateRules(rules string) []RuleError {
	var ruleErrors []RuleError
	for index, line := range strings.Split(rules, "\n") {
		if kind, valid := validateRule(line); !valid {
			ruleErrors = append(ruleErrors, RuleError{Line: index + 1, Kind: kind})
		}
	}
	return ruleErrors
}

// validateRule checks one line of filter rules, trimmed the same way as parseRule.
func validateRule(line string) (kind RuleErrorKind, valid bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return kind, true
	}

	fieldName, pattern, found := strings.Cut(line, "=")
	if !found {
		if slices.ContainsFunc(fieldNames, func(name string) bool { return strings.HasPrefix(line, name) }) {
			return RuleErrMissingSeparator, false
		}
		return RuleErrUnknownField, false
	}

	fieldName = strings.TrimSpace(fieldName)
	if !slices.Contains(fieldNames, fieldName) {
		return RuleErrUnknownField, false
	}

	pattern = strings.TrimSpace(pattern)
	switch {
	case pattern == "":
		return RuleErrEmptyPattern, false
	case fieldName == "EntryDate":
		if _, err := parseDatePattern(pattern); err != nil {
			return RuleErrInvalidDate, false
		}
	default:
		if _, err := regexp.Compile(pattern); err != nil {
			return RuleErrInvalidRegex, false
		}
	}

	return kind, true
}
