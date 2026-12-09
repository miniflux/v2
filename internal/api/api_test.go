// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package api // import "miniflux.app/v2/internal/api"

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/storage"
	"miniflux.app/v2/internal/version"
)

func TestNewHandlerHandlesOptionsRequests(t *testing.T) {
	apiHandler := NewHandler(nil, nil)

	request := httptest.NewRequest(http.MethodOptions, "/v1/users", nil)
	recorder := httptest.NewRecorder()

	apiHandler.ServeHTTP(recorder, request)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Errorf(`Unexpected status code: got %d, want %d`, got, http.StatusNoContent)
	}

	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf(`Unexpected Access-Control-Allow-Origin header: got %q, want %q`, got, "*")
	}

	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, DELETE, OPTIONS" {
		t.Errorf(`Unexpected Access-Control-Allow-Methods header: got %q, want %q`, got, "GET, POST, PUT, DELETE, OPTIONS")
	}

	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != "X-Auth-Token, Authorization, Content-Type, Accept" {
		t.Errorf(`Unexpected Access-Control-Allow-Headers header: got %q, want %q`, got, "X-Auth-Token, Authorization, Content-Type, Accept")
	}

	if got := recorder.Header().Get("Access-Control-Max-Age"); got != "3600" {
		t.Errorf(`Unexpected Access-Control-Max-Age header: got %q, want %q`, got, "3600")
	}
}

func TestVersionHandler(t *testing.T) {
	apiHandler := &handler{}
	request := httptest.NewRequest(http.MethodGet, "/v1/version", nil)
	recorder := httptest.NewRecorder()

	apiHandler.versionHandler(recorder, request)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf(`Unexpected status code: got %d, want %d`, got, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf(`Unexpected Content-Type header: got %q, want %q`, got, "application/json")
	}

	var responseBody versionResponse
	if err := json.NewDecoder(recorder.Body).Decode(&responseBody); err != nil {
		t.Fatal(err)
	}

	if responseBody.Version != version.Version {
		t.Errorf(`Unexpected version: got %q, want %q`, responseBody.Version, version.Version)
	}

	if responseBody.Commit != version.Commit {
		t.Errorf(`Unexpected commit: got %q, want %q`, responseBody.Commit, version.Commit)
	}

	if responseBody.BuildDate != version.BuildDate {
		t.Errorf(`Unexpected build date: got %q, want %q`, responseBody.BuildDate, version.BuildDate)
	}

	if responseBody.GoVersion != runtime.Version() {
		t.Errorf(`Unexpected Go version: got %q, want %q`, responseBody.GoVersion, runtime.Version())
	}

	if responseBody.Compiler != runtime.Compiler {
		t.Errorf(`Unexpected compiler: got %q, want %q`, responseBody.Compiler, runtime.Compiler)
	}

	if responseBody.Arch != runtime.GOARCH {
		t.Errorf(`Unexpected architecture: got %q, want %q`, responseBody.Arch, runtime.GOARCH)
	}

	if responseBody.OS != runtime.GOOS {
		t.Errorf(`Unexpected OS: got %q, want %q`, responseBody.OS, runtime.GOOS)
	}
}

func TestGetEntryIDsHandlerRequiresAuthentication(t *testing.T) {
	apiHandler := NewHandler(nil, nil)

	for _, test := range []struct {
		name  string
		query string
	}{
		{"no query", ""},
		{"invalid starred value", "?starred=maybe"},
		{"invalid status", "?status=invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids"+test.query, nil)
			recorder := httptest.NewRecorder()
			apiHandler.ServeHTTP(recorder, request)

			if got := recorder.Code; got != http.StatusUnauthorized {
				t.Errorf(`Unexpected status code: got %d, want %d`, got, http.StatusUnauthorized)
			}
		})
	}
}

func TestValidateEntryIDsFilters(t *testing.T) {
	for _, query := range []string{
		"", "status=read&status=unread&status=read", "tags=one&tags=two",
		"starred=false&globally_visible=true&order=category_title&direction=desc",
		"feed_id=1&category_id=1&before_entry_id=1&after_entry_id=1",
		"before=0&after=0&published_before=0&published_after=0&changed_before=0&changed_after=0",
		"before_entry_id=9223372036854775807&after_entry_id=9223372036854775807",
		"limit=invalid&offset=-1", // Legacy pagination parsing remains independent.
	} {
		t.Run("valid/"+query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids?"+query, nil)
			if err := validateEntryIDsFilters(request); err != nil {
				t.Fatal(err)
			}
			if _, err := parseEntryFilters(request, 0, 0); err != nil {
				t.Fatal(err)
			}
		})
	}

	for _, name := range []string{
		"feed_id", "category_id", "before_entry_id", "after_entry_id",
		"before", "after", "published_before", "published_after", "changed_before", "changed_after",
	} {
		for _, value := range []string{"", "invalid", "-1", "1.5", "9223372036854775808"} {
			t.Run("invalid/"+name+"/"+value, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids?"+url.Values{name: {value}}.Encode(), nil)
				if err := validateEntryIDsFilters(request); err == nil {
					t.Error(`Expected an error for the invalid numeric parameter, got nil`)
				}
			})
		}
	}
}

func TestValidateEntryIDsFiltersRejectsZeroIDs(t *testing.T) {
	for _, name := range []string{"feed_id", "category_id", "before_entry_id", "after_entry_id"} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids?"+name+"=0", nil)
			if err := validateEntryIDsFilters(request); err == nil {
				t.Error(`Expected an error for the zero ID, got nil`)
			}
		})
	}
}

func TestValidateEntryIDsFiltersRejectsMalformedQueryStrings(t *testing.T) {
	for _, query := range []string{
		"feed_id=%zz", "status=unread;status=read",
	} {
		t.Run(query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids?"+query, nil)
			if err := validateEntryIDsFilters(request); err == nil {
				t.Error(`Expected an error for the malformed query, got nil`)
			}
		})
	}
}

func TestParseEntryFiltersRejectsValuesPostgreSQLCannotAccept(t *testing.T) {
	queries := []string{"search=%00", "search=%ff", "tags=%00", "tags=%ff", "tags=one&tags=%ff"}
	for _, name := range []string{"before", "after", "published_before", "published_after", "changed_before", "changed_after"} {
		queries = append(queries, name+"=9223372036854775807", name+"="+strconv.FormatInt(maxEntryFilterTimestamp, 10))
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries?"+query, nil)
			if _, err := parseEntryFilters(request, 0, 0); err == nil {
				t.Error(`Expected an error for the value that PostgreSQL rejects, got nil`)
			}
		})
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/entries?before="+strconv.FormatInt(maxEntryFilterTimestamp-1, 10)+"&search=caf%C3%A9", nil)
	if _, err := parseEntryFilters(request, 0, 0); err != nil {
		t.Errorf(`Parsing the last valid timestamp and UTF-8 search text: got error %v, want nil`, err)
	}
}

// formatStarred describes an optional starred filter in failure messages.
func formatStarred(starred *bool) string {
	if starred == nil {
		return "nil"
	}
	return strconv.FormatBool(*starred)
}

func TestParseEntryFiltersPreservesEndpointCompatibility(t *testing.T) {
	for _, test := range []struct {
		routeFeedID     int64
		routeCategoryID int64
		query           string
		feedID          int64
		categoryID      int64
		starred         *bool
		globallyVisible bool
	}{
		{query: "feed_id=12&category_id=20", feedID: 12, categoryID: 20},
		{query: "feed_id=invalid&category_id=-1"},
		{query: "feed_id=0&category_id=0"},
		// Route IDs scope the endpoint: the query string cannot replace or clear them.
		{routeFeedID: 11, query: "", feedID: 11},
		{routeFeedID: 11, query: "feed_id=12", feedID: 11},
		{routeFeedID: 11, query: "feed_id=0", feedID: 11},
		{routeFeedID: 11, query: "category_id=20", feedID: 11, categoryID: 20},
		{routeCategoryID: 10, query: "category_id=20", categoryID: 10},
		{routeCategoryID: 10, query: "category_id=0", categoryID: 10},
		{routeCategoryID: 10, query: "feed_id=12", feedID: 12, categoryID: 10},
		{routeFeedID: 11, query: "feed_id=&category_id=", feedID: 11},
		// The route's own ID always wins, so an invalid query value for it is ignored.
		{routeFeedID: 11, query: "feed_id=-1", feedID: 11},
		{routeFeedID: 11, query: "feed_id=invalid", feedID: 11},
		{routeCategoryID: 10, query: "category_id=-1", categoryID: 10},
		{routeCategoryID: 10, query: "category_id=invalid", categoryID: 10},
		{query: "starred=1", starred: new(true)},
		{query: "starred=0", starred: new(false)},
		{query: "starred=invalid"},
		{query: "globally_visible=invalid", globallyVisible: true},
		{query: "globally_visible=false"},
	} {
		t.Run(fmt.Sprintf("feed=%d/category=%d/%s", test.routeFeedID, test.routeCategoryID, test.query), func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries?"+test.query, nil)
			filters, err := parseEntryFilters(request, test.routeFeedID, test.routeCategoryID)
			if err != nil {
				t.Fatal(err)
			}
			if filters.feedID != test.feedID || filters.categoryID != test.categoryID || filters.globallyVisible != test.globallyVisible {
				t.Errorf(`Unexpected filters: got feed=%d category=%d globally_visible=%t, want feed=%d category=%d globally_visible=%t`, filters.feedID, filters.categoryID, filters.globallyVisible, test.feedID, test.categoryID, test.globallyVisible)
			}
			if !reflect.DeepEqual(filters.starred, test.starred) {
				t.Errorf(`Unexpected starred filter: got %s, want %s`, formatStarred(filters.starred), formatStarred(test.starred))
			}
		})
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/entries?status=read&status=unread&status=read&tags=one&tags=two", nil)
	filters, err := parseEntryFilters(request, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(filters.statuses, []string{"read", "unread", "read"}) || !slices.Equal(filters.tags, []string{"one", "two"}) {
		t.Errorf(`Unexpected list filters: got statuses %v and tags %v, want %v and %v`, filters.statuses, filters.tags, []string{"read", "unread", "read"}, []string{"one", "two"})
	}
}

func TestParseEntryFiltersRejectsInvalidRouteScopedQueryIDs(t *testing.T) {
	for _, route := range []struct {
		name               string
		feedID, categoryID int64
		param              string
	}{
		{"feed", 11, 0, "category_id"},
		{"category", 0, 10, "feed_id"},
	} {
		for _, query := range []string{
			route.param + "=-1",
			route.param + "=invalid",
			route.param + "=9223372036854775808",
			route.param + "=%zz",
			route.param + "=-1;",
			route.param + "=&" + route.param + "=-1",
			route.param + "=1&" + route.param + "=invalid",
		} {
			t.Run(route.name+"/"+query, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodGet, "/v1/entries?"+query, nil)
				if _, err := parseEntryFilters(request, route.feedID, route.categoryID); err == nil {
					t.Error(`Expected an error for the invalid scope query ID, got nil`)
				}
			})
		}
	}
}

// failingDriver is a database/sql driver whose connections always fail, so a handler
// that reaches the store returns an error instead of crashing on a nil store.
type failingDriver struct{}

func (failingDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("no database in unit tests")
}

func init() {
	sql.Register("api-unit-test-failing", failingDriver{})
}

func newFailingStoreHandler(t *testing.T) *handler {
	t.Helper()
	db, err := sql.Open("api-unit-test-failing", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &handler{store: storage.NewStorage(db)}
}

func TestRouteScopedEntryHandlersRejectInvalidScopeQueryIDs(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		pathValues map[string]string
		handle     func(*handler, http.ResponseWriter, *http.Request)
	}{
		{
			name:       "feed route",
			path:       "/v1/feeds/11/entries?category_id=-1",
			pathValues: map[string]string{"feedID": "11"},
			handle:     (*handler).getFeedEntriesHandler,
		},
		{
			name:       "category route",
			path:       "/v1/categories/10/entries?feed_id=invalid",
			pathValues: map[string]string{"categoryID": "10"},
			handle:     (*handler).getCategoryEntriesHandler,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			for name, value := range test.pathValues {
				request.SetPathValue(name, value)
			}
			recorder := httptest.NewRecorder()

			test.handle(newFailingStoreHandler(t), recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Errorf(`Unexpected status code: got %d, want %d`, recorder.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestParseEntryIDsParams(t *testing.T) {
	for _, test := range []struct {
		name   string
		query  string
		limit  int
		offset int
	}{
		{"defaults", "", 10000, 0},
		{"custom values", "?limit=500&offset=100", 500, 100},
		{"limit capped at maximum", "?limit=99999", 10000, 0},
		{"zero limit uses default", "?limit=0", 10000, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/entries/ids"+test.query, nil)
			limit, offset := parseEntryIDsParams(request)

			if limit != test.limit {
				t.Errorf(`Unexpected limit: got %d, want %d`, limit, test.limit)
			}

			if offset != test.offset {
				t.Errorf(`Unexpected offset: got %d, want %d`, offset, test.offset)
			}
		})
	}
}

func TestDecodeJSONBodyRequiresJSONContentType(t *testing.T) {
	testCases := []struct {
		name        string
		contentType string
		body        string
		wantDecoded bool
		wantStatus  int
	}{
		{"json", "application/json", `{"title":"news"}`, true, http.StatusOK},
		{"json with charset", "application/json; charset=utf-8", `{"title":"news"}`, true, http.StatusOK},
		{"json in mixed case", "Application/JSON", `{"title":"news"}`, true, http.StatusOK},
		{"missing content type", "", `{"title":"news"}`, false, http.StatusUnsupportedMediaType},
		{"text/plain", "text/plain", `{"title":"news"}`, false, http.StatusUnsupportedMediaType},
		{"form", "application/x-www-form-urlencoded", `{"title":"news"}`, false, http.StatusUnsupportedMediaType},
		{"multipart", "multipart/form-data", `{"title":"news"}`, false, http.StatusUnsupportedMediaType},
		{"malformed json", "application/json", `{"title":`, false, http.StatusBadRequest},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/categories", strings.NewReader(testCase.body))
			if testCase.contentType != "" {
				request.Header.Set("Content-Type", testCase.contentType)
			}
			recorder := httptest.NewRecorder()

			var target struct {
				Title string `json:"title"`
			}
			decoded := decodeJSONBody(recorder, request, &target)

			if decoded != testCase.wantDecoded {
				t.Fatalf(`Unexpected result: got %v, want %v`, decoded, testCase.wantDecoded)
			}
			if decoded && target.Title != "news" {
				t.Errorf(`Unexpected title: got %q, want %q`, target.Title, "news")
			}
			if got := recorder.Code; got != testCase.wantStatus {
				t.Errorf(`Unexpected status code: got %d, want %d`, got, testCase.wantStatus)
			}
		})
	}
}

func TestNewHandlerSupportsBasePathStripping(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		path   string
	}{
		{name: "empty base path", prefix: "", path: "/v1/users"},
		{name: "non empty base path", prefix: "/base", path: "/base/v1/users"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			apiHandler := http.StripPrefix(test.prefix, NewHandler(nil, nil))

			request := httptest.NewRequest(http.MethodOptions, test.path, nil)
			recorder := httptest.NewRecorder()

			apiHandler.ServeHTTP(recorder, request)

			if got := recorder.Code; got != http.StatusNoContent {
				t.Errorf(`Unexpected status code: got %d, want %d`, got, http.StatusNoContent)
			}
		})
	}
}

func TestBasicAuthIsRejectedWhenLocalAuthDisabled(t *testing.T) {
	t.Setenv("DISABLE_LOCAL_AUTH", "1")
	t.Setenv("OAUTH2_PROVIDER", "oidc")
	t.Setenv("OAUTH2_CLIENT_ID", "client")
	t.Setenv("OAUTH2_CLIENT_SECRET", "secret")
	t.Setenv("OAUTH2_REDIRECT_URL", "https://example.org/oauth2/oidc/callback")
	t.Setenv("OAUTH2_OIDC_DISCOVERY_ENDPOINT", "https://example.org")

	parsedOptions, err := config.NewConfigParser().ParseEnvironmentVariables()
	if err != nil {
		t.Fatalf(`Unable to configure test options: %v`, err)
	}

	previousOptions := config.Opts
	config.Opts = parsedOptions
	t.Cleanup(func() {
		config.Opts = previousOptions
	})

	apiHandler := NewHandler(nil, nil)

	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.SetBasicAuth("admin", "password")
	recorder := httptest.NewRecorder()

	apiHandler.ServeHTTP(recorder, request)

	if got := recorder.Code; got != http.StatusUnauthorized {
		t.Errorf(`Unexpected status code: got %d, want %d`, got, http.StatusUnauthorized)
	}
}

func TestBasicAuthIsRejectedForBrowserRequestsThatChangeData(t *testing.T) {
	apiHandler := NewHandler(nil, nil)

	testCases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/v1/users"},
		{http.MethodPut, "/v1/users/1"},
		{http.MethodDelete, "/v1/users/1"},
	}

	for _, testCase := range testCases {
		for _, origin := range []string{"https://attacker.example", "null"} {
			t.Run(testCase.method+" "+testCase.path+" from "+origin, func(t *testing.T) {
				request := httptest.NewRequest(testCase.method, testCase.path, nil)
				request.SetBasicAuth("admin", "password")
				request.Header.Set("Origin", origin)
				recorder := httptest.NewRecorder()

				apiHandler.ServeHTTP(recorder, request)

				if got := recorder.Code; got != http.StatusForbidden {
					t.Errorf(`Unexpected status code: got %d, want %d`, got, http.StatusForbidden)
				}
			})
		}
	}
}
