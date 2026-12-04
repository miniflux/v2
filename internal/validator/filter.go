// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package validator // import "miniflux.app/v2/internal/validator"

import (
	"strings"

	"miniflux.app/v2/internal/locale"
	"miniflux.app/v2/internal/reader/filter"
)

// IsValidFilterRules validates block or keep filter rules the way the filter applies them.
func IsValidFilterRules(filterEntryRules string, filterType string) *locale.LocalizedError {
	ruleErrors := filter.ValidateRules(filterEntryRules)
	if len(ruleErrors) == 0 {
		return nil
	}

	ruleError := ruleErrors[0]
	switch ruleError.Kind {
	case filter.RuleErrMissingSeparator:
		return locale.NewLocalizedError("error.settings_"+filterType+"_rule_separator_required", ruleError.Line)
	case filter.RuleErrEmptyPattern:
		return locale.NewLocalizedError("error.settings_"+filterType+"_rule_regex_required", ruleError.Line)
	case filter.RuleErrInvalidRegex:
		return locale.NewLocalizedError("error.settings_"+filterType+"_rule_invalid_regex", ruleError.Line)
	case filter.RuleErrInvalidDate:
		return locale.NewLocalizedError("error.settings_"+filterType+"_rule_invalid_date", ruleError.Line)
	default:
		return locale.NewLocalizedError("error.settings_"+filterType+"_rule_fieldname_invalid", ruleError.Line, "'"+strings.Join(filter.FieldNames(), "', '")+"'")
	}
}
