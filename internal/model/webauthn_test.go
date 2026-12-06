// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model // import "miniflux.app/v2/internal/model"

import "testing"

func TestWebAuthnCredentialCloneWarning(t *testing.T) {
	var c WebAuthnCredential
	if c.CloneWarning() {
		t.Error("Expected CloneWarning to be false by default")
	}
	c.Credential.Authenticator.CloneWarning = true
	if !c.CloneWarning() {
		t.Error("Expected CloneWarning to reflect the authenticator flag")
	}
}
