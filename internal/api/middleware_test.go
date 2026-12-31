// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/model"
)

// newWebSessionAuthTestMiddleware returns a middleware whose session and
// user lookups are faked, together with a signed-in session and its cookie
// value.
func newWebSessionAuthTestMiddleware(t *testing.T) (*middleware, *model.WebSession, string) {
	t.Helper()

	user := &model.User{ID: 42, Username: "oidc-user", Timezone: "Europe/Paris"}
	session, secret := model.NewWebSession("test-agent", "127.0.0.1")
	session.SetUser(user)

	m := &middleware{
		webSessionByID: func(sessionID string) (*model.WebSession, error) {
			if sessionID == session.ID {
				return session, nil
			}
			return nil, nil
		},
		userByID: func(userID int64) (*model.User, error) {
			if userID == user.ID {
				return user, nil
			}
			return nil, nil
		},
	}

	return m, session, session.ID + "." + secret
}

func TestValidateWebSessionAuthAllowsAPIKeyCreation(t *testing.T) {
	m, session, cookieValue := newWebSessionAuthTestMiddleware(t)

	var authenticatedUserID int64
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !request.IsAuthenticated(r) {
			t.Error("Expected the request to be authenticated")
		}
		authenticatedUserID = request.UserID(r)
		w.WriteHeader(http.StatusCreated)
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookieValue})
	req.Header.Set("X-Csrf-Token", session.CSRF())
	rec := httptest.NewRecorder()

	m.validateWebSessionAuth(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("Unexpected status code: got %d, want %d", rec.Code, http.StatusCreated)
	}
	if authenticatedUserID != 42 {
		t.Errorf("Unexpected authenticated user ID: got %d, want 42", authenticatedUserID)
	}
}

func TestValidateWebSessionAuthRejectsMissingCSRFToken(t *testing.T) {
	m, _, cookieValue := newWebSessionAuthTestMiddleware(t)

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookieValue})
	rec := httptest.NewRecorder()

	m.validateWebSessionAuth(next).ServeHTTP(rec, req)

	if nextCalled {
		t.Error("Expected the next handler not to be called without a CSRF token")
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("Unexpected status code: got %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestValidateWebSessionAuthOnlyAppliesToAPIKeyCreation(t *testing.T) {
	m, session, cookieValue := newWebSessionAuthTestMiddleware(t)

	tests := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/api-keys"},
		{http.MethodDelete, "/v1/api-keys/1"},
		{http.MethodPost, "/v1/feeds"},
		{http.MethodGet, "/v1/me"},
	}

	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var authenticated bool
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				authenticated = request.IsAuthenticated(r)
			})

			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookieValue})
			req.Header.Set("X-Csrf-Token", session.CSRF())
			rec := httptest.NewRecorder()

			m.validateWebSessionAuth(next).ServeHTTP(rec, req)

			if authenticated {
				t.Error("Expected the web session not to authenticate this route")
			}
		})
	}
}

func TestValidateWebSessionAuthFallsThroughWithoutSession(t *testing.T) {
	m, _, _ := newWebSessionAuthTestMiddleware(t)

	tests := []struct {
		name   string
		cookie *http.Cookie
	}{
		{"no cookie", nil},
		{"malformed cookie", &http.Cookie{Name: sessionCookieName, Value: "invalid"}},
		{"unknown session", &http.Cookie{Name: sessionCookieName, Value: "unknown.secret"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				if request.IsAuthenticated(r) {
					t.Error("Expected the request not to be authenticated")
				}
			})

			req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", nil)
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			rec := httptest.NewRecorder()

			m.validateWebSessionAuth(next).ServeHTTP(rec, req)

			if !nextCalled {
				t.Error("Expected the request to fall through to Basic authentication")
			}
		})
	}
}

func TestParseSessionCookie(t *testing.T) {
	tests := []struct {
		value     string
		sessionID string
		secret    string
		ok        bool
	}{
		{"abc.def", "abc", "def", true},
		{"", "", "", false},
		{"abc", "", "", false},
		{".def", "", "", false},
		{"abc.", "", "", false},
	}

	for _, tc := range tests {
		sessionID, secret, ok := parseSessionCookie(tc.value)
		if sessionID != tc.sessionID || secret != tc.secret || ok != tc.ok {
			t.Errorf("parseSessionCookie(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.value, sessionID, secret, ok, tc.sessionID, tc.secret, tc.ok)
		}
	}
}
