// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"testing"

	miniflux "miniflux.app/v2/client"
	"miniflux.app/v2/internal/http/server/servertest"
)

func TestHealthcheckEndpoint(t *testing.T) {
	t.Parallel()

	client := miniflux.NewClient(servertest.Require(t).URL)
	if err := client.Healthcheck(); err != nil {
		t.Fatal(err)
	}
}

func TestVersionEndpoint(t *testing.T) {
	t.Parallel()

	client := newAdminClient(t)
	version, err := client.Version()
	if err != nil {
		t.Fatal(err)
	}

	if version.Version == "" {
		t.Errorf(`Unexpected version: got %q, want nonempty`, version.Version)
	}

	if version.Commit == "" {
		t.Errorf(`Unexpected commit: got %q, want nonempty`, version.Commit)
	}

	if version.BuildDate == "" {
		t.Errorf(`Unexpected build date: got %q, want nonempty`, version.BuildDate)
	}

	if version.GoVersion == "" {
		t.Errorf(`Unexpected Go version: got %q, want nonempty`, version.GoVersion)
	}

	if version.Compiler == "" {
		t.Errorf(`Unexpected compiler: got %q, want nonempty`, version.Compiler)
	}

	if version.Arch == "" {
		t.Errorf(`Unexpected architecture: got %q, want nonempty`, version.Arch)
	}

	if version.OS == "" {
		t.Errorf(`Unexpected OS: got %q, want nonempty`, version.OS)
	}
}

func TestInvalidCredentials(t *testing.T) {
	t.Parallel()

	client := miniflux.NewClient(servertest.Require(t).URL, "invalid", "invalid")
	_, err := client.Users()
	if !errors.Is(err, miniflux.ErrNotAuthorized) {
		t.Errorf(`Listing users with invalid credentials: got error %v, want %v`, err, miniflux.ErrNotAuthorized)
	}
}
