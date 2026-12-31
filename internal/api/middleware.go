// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api // import "miniflux.app/v2/internal/api"

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/crypto"
	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
	"miniflux.app/v2/internal/model"
	"miniflux.app/v2/internal/storage"
)

// sessionCookieName is the name of the web session cookie set by the UI.
// It must stay in sync with the constant of the same name in internal/ui.
const sessionCookieName = "MinifluxSessionID"

type middleware struct {
	store *storage.Storage

	// Injectable lookups so the web session authentication can be unit
	// tested without a database.
	webSessionByID func(sessionID string) (*model.WebSession, error)
	userByID       func(userID int64) (*model.User, error)
}

func newMiddleware(s *storage.Storage) *middleware {
	return &middleware{
		store:          s,
		webSessionByID: s.WebSessionByID,
		userByID:       s.UserByID,
	}
}
func (m *middleware) withCORSHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "X-Auth-Token, Authorization, Content-Type, Accept, X-Csrf-Token")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Max-Age", "3600")
			response.NoContent(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *middleware) validateAPIKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := request.ClientIP(r)
		token := r.Header.Get("X-Auth-Token")

		if token == "" {
			slog.Debug("[API] Skipped API token authentication because no API Key has been provided",
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			next.ServeHTTP(w, r)
			return
		}

		user, err := m.store.UserByAPIKey(token)
		if err != nil {
			response.JSONServerError(w, r, err)
			return
		}

		if user == nil {
			slog.Warn("[API] No user found with the provided API key",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		slog.Info("[API] User authenticated successfully with the API Token Authentication",
			slog.Bool("authentication_successful", true),
			slog.String("client_ip", clientIP),
			slog.String("user_agent", r.UserAgent()),
			slog.String("username", user.Username),
			slog.String("request_uri", r.URL.Path),
		)

		m.store.SetLastLogin(user.ID)
		m.store.SetAPIKeyUsedTimestamp(user.ID, token)

		ctx := r.Context()
		ctx = context.WithValue(ctx, request.UserIDContextKey, user.ID)
		ctx = context.WithValue(ctx, request.UserTimezoneContextKey, user.Timezone)
		ctx = context.WithValue(ctx, request.IsAdminUserContextKey, user.IsAdmin)
		ctx = context.WithValue(ctx, request.IsAuthenticatedContextKey, true)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}


// validateWebSessionAuth lets a signed-in web session create an API key
// through the REST API. This is the bootstrap path for users who cannot use
// Basic authentication, e.g. OIDC users when local authentication is
// disabled (DISABLE_LOCAL_AUTH): they have a web session but neither a
// password nor an API key yet.
//
// The exception is deliberately narrow:
//   - it only applies to POST /v1/api-keys; every other API route still
//     requires an API key or Basic authentication;
//   - the session cookie alone is not enough: the request must also carry
//     the session CSRF token in the X-Csrf-Token header, exactly like the
//     web UI does for state-changing requests. A cross-site form or fetch
//     cannot read that token, so this does not open a CSRF hole;
//   - when no (valid) session cookie is present the request falls through
//     to Basic authentication unchanged, preserving the existing behaviour
//     for API clients.
func (m *middleware) validateWebSessionAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if request.IsAuthenticated(r) || !isAPIKeyCreationRequest(r) {
			next.ServeHTTP(w, r)
			return
		}

		sessionID, secret, ok := parseSessionCookie(request.CookieValue(r, sessionCookieName))
		if !ok {
			next.ServeHTTP(w, r)
			return
		}

		session, err := m.webSessionByID(sessionID)
		if err != nil {
			response.JSONServerError(w, r, err)
			return
		}

		if session == nil || !session.VerifySecret(secret) || !session.IsAuthenticated() {
			// Not a signed-in session: let Basic authentication decide,
			// so the response stays the usual 401 challenge.
			next.ServeHTTP(w, r)
			return
		}

		clientIP := request.ClientIP(r)
		if !crypto.ConstantTimeCmp(session.CSRF(), r.Header.Get("X-Csrf-Token")) {
			slog.Warn("[API] Blocking web session API key creation with an invalid or missing CSRF token",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONForbidden(w, r)
			return
		}

		userID, _ := session.UserID()
		user, err := m.userByID(userID)
		if err != nil {
			response.JSONServerError(w, r, err)
			return
		}
		if user == nil {
			response.JSONUnauthorized(w, r)
			return
		}

		slog.Info("[API] User authenticated successfully with the Web Session Authentication",
			slog.Bool("authentication_successful", true),
			slog.String("client_ip", clientIP),
			slog.String("user_agent", r.UserAgent()),
			slog.String("username", user.Username),
			slog.String("request_uri", r.URL.Path),
		)

		ctx := r.Context()
		ctx = context.WithValue(ctx, request.WebSessionContextKey, session)
		ctx = context.WithValue(ctx, request.UserIDContextKey, user.ID)
		ctx = context.WithValue(ctx, request.UserTimezoneContextKey, user.Timezone)
		ctx = context.WithValue(ctx, request.IsAdminUserContextKey, user.IsAdmin)
		ctx = context.WithValue(ctx, request.IsAuthenticatedContextKey, true)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// isAPIKeyCreationRequest reports whether the request creates an API key,
// the only API operation a web session may authenticate.
func isAPIKeyCreationRequest(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == "/v1/api-keys"
}

// parseSessionCookie splits the "<sessionID>.<secret>" cookie value set by
// the web UI.
func parseSessionCookie(cookieValue string) (sessionID, secret string, ok bool) {
	sessionID, secret, ok = strings.Cut(cookieValue, ".")
	if !ok || sessionID == "" || secret == "" {
		return "", "", false
	}
	return sessionID, secret, true
}

func (m *middleware) validateBasicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if request.IsAuthenticated(r) {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("WWW-Authenticate", `Basic realm="Restricted"`)

		clientIP := request.ClientIP(r)
		username, password, authOK := r.BasicAuth()
		if !authOK {
			slog.Warn("[API] No Basic HTTP Authentication header sent with the request",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != "" {
			slog.Warn("[API] Blocking Basic HTTP Authentication from a browser request",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
				slog.String("origin", r.Header.Get("Origin")),
			)
			response.JSONForbidden(w, r)
			return
		}

		if config.Opts.DisableLocalAuth() {
			slog.Warn("[API] Blocking Basic HTTP Authentication attempt, local auth is disabled",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		if username == "" || password == "" {
			slog.Warn("[API] Empty username or password provided during Basic HTTP Authentication",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		if err := m.store.CheckPassword(username, password); err != nil {
			slog.Warn("[API] Invalid username or password provided during Basic HTTP Authentication",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("username", username),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		user, err := m.store.UserByUsername(username)
		if err != nil {
			response.JSONServerError(w, r, err)
			return
		}

		if user == nil {
			slog.Warn("[API] User not found while using Basic HTTP Authentication",
				slog.Bool("authentication_failed", true),
				slog.String("client_ip", clientIP),
				slog.String("user_agent", r.UserAgent()),
				slog.String("username", username),
				slog.String("request_uri", r.URL.Path),
			)
			response.JSONUnauthorized(w, r)
			return
		}

		slog.Info("[API] User authenticated successfully with the Basic HTTP Authentication",
			slog.Bool("authentication_successful", true),
			slog.String("client_ip", clientIP),
			slog.String("user_agent", r.UserAgent()),
			slog.String("username", username),
			slog.String("request_uri", r.URL.Path),
		)

		m.store.SetLastLogin(user.ID)

		ctx := r.Context()
		ctx = context.WithValue(ctx, request.UserIDContextKey, user.ID)
		ctx = context.WithValue(ctx, request.UserTimezoneContextKey, user.Timezone)
		ctx = context.WithValue(ctx, request.IsAdminUserContextKey, user.IsAdmin)
		ctx = context.WithValue(ctx, request.IsAuthenticatedContextKey, true)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
