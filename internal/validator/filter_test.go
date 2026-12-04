// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package validator // import "miniflux.app/v2/internal/validator"

import "testing"

func TestIsValidFilterRules(t *testing.T) {
	tests := []struct {
		name    string
		rules   string
		wantErr bool
	}{
		{
			name:    "valid single rule",
			rules:   "EntryTitle=foo",
			wantErr: false,
		},
		{
			name:    "valid multiple rules",
			rules:   "EntryTitle=foo\nEntryContent=bar",
			wantErr: false,
		},
		{
			name:    "invalid field name",
			rules:   "Title=foo",
			wantErr: true,
		},
		{
			name:    "missing separator",
			rules:   "EntryTitle:foo",
			wantErr: true,
		},
		{
			name:    "empty regex",
			rules:   "EntryTitle=",
			wantErr: true,
		},
		{
			name:    "invalid regex",
			rules:   "EntryTitle=[",
			wantErr: true,
		},
		{
			name:    "valid date rule",
			rules:   "EntryDate=max-age:30d",
			wantErr: false,
		},
		{
			name:    "invalid date rule",
			rules:   "EntryDate=max-age:30days",
			wantErr: true,
		},
		{
			name:    "trailing newline",
			rules:   "EntryTitle=foo\n",
			wantErr: false,
		},
		{
			name:    "spaces around the separator",
			rules:   "EntryTitle = foo",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.name, func(t *testing.T) {
			err := IsValidFilterRules(tc.rules, "block")
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error=%v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestIsValidFilterRulesInvalidDateMessage(t *testing.T) {
	err := IsValidFilterRules("EntryTitle=foo\nEntryDate=last-week", "keep")
	if err == nil {
		t.Fatal("expected an error for an invalid date rule")
	}

	expected := "Invalid Keep rule: rule #2's pattern is not a valid date filter (future, before:YYYY-MM-DD, after:YYYY-MM-DD, between:YYYY-MM-DD,YYYY-MM-DD or max-age:30d)"
	if got := err.String(); got != expected {
		t.Fatalf("unexpected error message:\ngot:  %s\nwant: %s", got, expected)
	}
}
