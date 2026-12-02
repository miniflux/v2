// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package fetcher // import "miniflux.app/v2/internal/reader/fetcher"

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/proxyrotator"
)

func TestNewRequestBuilder(t *testing.T) {
	builder := NewRequestBuilder()
	if builder == nil {
		t.Fatal("NewRequestBuilder should not return nil")
	}
	if builder.clientTimeout != defaultHTTPClientTimeout {
		t.Errorf("Expected default timeout %d, got %d", defaultHTTPClientTimeout, builder.clientTimeout)
	}
	if builder.headers == nil {
		t.Fatal("Headers should be initialized")
	}
}

func TestRequestBuilder_WithHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Custom-Header") != "custom-value" {
			t.Errorf("Expected Custom-Header to be 'custom-value', got '%s'", r.Header.Get("Custom-Header"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.WithHeader("Custom-Header", "custom-value").ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_WithETag(t *testing.T) {
	tests := []struct {
		name     string
		etag     string
		expected string
	}{
		{"with etag", "test-etag", "test-etag"},
		{"empty etag", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("If-None-Match") != tt.expected {
					t.Errorf("Expected If-None-Match to be '%s', got '%s'", tt.expected, r.Header.Get("If-None-Match"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			builder := NewRequestBuilder()
			resp, err := builder.WithETag(tt.etag).ExecuteRequest(server.URL)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			defer resp.Body.Close()
		})
	}
}

func TestRequestBuilder_WithLastModified(t *testing.T) {
	tests := []struct {
		name         string
		lastModified string
		expected     string
	}{
		{"with last modified", "Mon, 02 Jan 2006 15:04:05 GMT", "Mon, 02 Jan 2006 15:04:05 GMT"},
		{"empty last modified", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("If-Modified-Since") != tt.expected {
					t.Errorf("Expected If-Modified-Since to be '%s', got '%s'", tt.expected, r.Header.Get("If-Modified-Since"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			builder := NewRequestBuilder()
			resp, err := builder.WithLastModified(tt.lastModified).ExecuteRequest(server.URL)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			defer resp.Body.Close()
		})
	}
}

func TestRequestBuilder_WithUserAgent(t *testing.T) {
	tests := []struct {
		name           string
		userAgent      string
		defaultAgent   string
		expectedHeader string
	}{
		{"custom user agent", "CustomAgent/1.0", "DefaultAgent/1.0", "CustomAgent/1.0"},
		{"default user agent", "", "DefaultAgent/1.0", "DefaultAgent/1.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("User-Agent") != tt.expectedHeader {
					t.Errorf("Expected User-Agent to be '%s', got '%s'", tt.expectedHeader, r.Header.Get("User-Agent"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			builder := NewRequestBuilder()
			resp, err := builder.WithUserAgent(tt.userAgent, tt.defaultAgent).ExecuteRequest(server.URL)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			defer resp.Body.Close()
		})
	}
}

func TestRequestBuilder_WithCookie(t *testing.T) {
	tests := []struct {
		name     string
		cookie   string
		expected string
	}{
		{"with cookie", "session=abc123; lang=en", "session=abc123; lang=en"},
		{"empty cookie", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cookie") != tt.expected {
					t.Errorf("Expected Cookie to be '%s', got '%s'", tt.expected, r.Header.Get("Cookie"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			builder := NewRequestBuilder()
			resp, err := builder.WithCookie(tt.cookie, server.URL).ExecuteRequest(server.URL)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			defer resp.Body.Close()
		})
	}
}

func TestRequestBuilder_WithCookieOnlySentToSameSite(t *testing.T) {
	// The proxy receives the requests sent to any host, so no DNS is needed.
	receivedCookies := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case receivedCookies <- r.Header.Get("Cookie"):
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	proxyURL, err := url.Parse(proxyServer.URL)
	if err != nil {
		t.Fatalf("Unable to parse proxy URL: %v", err)
	}

	// The same builder is used for all requests, like when scraping the entries of a feed.
	builder := NewRequestBuilder().
		WithCustomApplicationProxyURL(proxyURL).
		UseCustomApplicationProxyURL(true).
		WithCookie("session=secret", "https://feeds.example.org/rss.xml")

	tests := []struct {
		requestURL string
		expected   string
	}{
		{"http://feeds.example.org/rss.xml", "session=secret"},
		{"http://www.example.org/article.html", "session=secret"},
		{"http://example.org/favicon.ico", "session=secret"},
		{"http://example.net/article.html", ""},
		{"http://feeds.example.org.example.net/rss.xml", ""},
		{"http://cdn.example.com/icon.png", ""},
	}

	for _, tt := range tests {
		resp, err := builder.ExecuteRequest(tt.requestURL)
		if err != nil {
			t.Fatalf("Expected no error for %q, got %v", tt.requestURL, err)
		}
		resp.Body.Close()

		select {
		case cookie := <-receivedCookies:
			if cookie != tt.expected {
				t.Errorf("Expected Cookie for %q to be %q, got %q", tt.requestURL, tt.expected, cookie)
			}
		default:
			t.Fatalf("Expected request to %q to be sent through the proxy", tt.requestURL)
		}
	}
}

func TestRequestBuilder_WithCookieNotForwardedOnRedirectToAnotherSite(t *testing.T) {
	type receivedRequest struct {
		host   string
		cookie string
	}

	receivedRequests := make(chan receivedRequest, 2)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case receivedRequests <- receivedRequest{r.Host, r.Header.Get("Cookie")}:
		default:
		}

		if r.Host == "www.example.org" {
			http.Redirect(w, r, "http://example.net/article.html", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	proxyURL, err := url.Parse(proxyServer.URL)
	if err != nil {
		t.Fatalf("Unable to parse proxy URL: %v", err)
	}

	builder := NewRequestBuilder().
		WithCustomApplicationProxyURL(proxyURL).
		UseCustomApplicationProxyURL(true).
		WithCookie("session=secret", "https://feeds.example.org/rss.xml")

	resp, err := builder.ExecuteRequest("http://www.example.org/article.html")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	resp.Body.Close()

	if len(receivedRequests) != 2 {
		t.Fatalf("Expected the redirect to be followed, got %d requests", len(receivedRequests))
	}

	if request := <-receivedRequests; request.cookie != "session=secret" {
		t.Errorf("Expected Cookie for %q to be %q, got %q", request.host, "session=secret", request.cookie)
	}

	if request := <-receivedRequests; request.host != "example.net" || request.cookie != "" {
		t.Errorf("Expected no Cookie to be forwarded to example.net, got %q for %q", request.cookie, request.host)
	}
}

func TestIsSameSite(t *testing.T) {
	tests := []struct {
		host     string
		siteHost string
		expected bool
	}{
		{"example.org", "example.org", true},
		{"www.example.org", "example.org", true},
		{"example.org", "www.example.org", true},
		{"www.example.org", "feeds.example.org", true},
		{"WWW.Example.ORG", "feeds.example.org", true},
		{"news.example.co.uk", "www.example.co.uk", true},
		{"xn--bcher-kva.example", "www.bücher.example", true},
		{"example.net", "example.org", false},
		{"notexample.org", "example.org", false},
		{"example.org.example.net", "example.org", false},
		{"attacker.co.uk", "example.co.uk", false},
		{"attacker.CO.UK", "www.example.CO.UK", false},
		{"bob.github.io", "alice.github.io", false},
		{"127.0.0.1", "127.0.0.1", true},
		{"10.0.0.1", "192.168.0.1", false},
		{"::1", "::1", true},
		{"localhost", "localhost", true},
		{"intranet", "localhost", false},
		{"", "example.org", false},
		{"example.org", "", false},
		{"", "", false},
	}

	for _, tt := range tests {
		if got := isSameSite(tt.host, tt.siteHost); got != tt.expected {
			t.Errorf("isSameSite(%q, %q) = %v, expected %v", tt.host, tt.siteHost, got, tt.expected)
		}
	}
}

func TestRequestBuilder_WithUsernameAndPassword(t *testing.T) {
	tests := []struct {
		name     string
		username string
		password string
		expected string
	}{
		{"with credentials", "test", "password", "Basic dGVzdDpwYXNzd29yZA=="}, // base64 of "test:password"
		{"empty username", "", "password", ""},
		{"empty password", "test", "", ""},
		{"both empty", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != tt.expected {
					t.Errorf("Expected Authorization to be '%s', got '%s'", tt.expected, r.Header.Get("Authorization"))
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			builder := NewRequestBuilder()
			resp, err := builder.WithUsernameAndPassword(tt.username, tt.password).ExecuteRequest(server.URL)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			defer resp.Body.Close()
		})
	}
}

func TestRequestBuilder_CredentialsNotLogged(t *testing.T) {
	credentialHeaders := map[string]string{
		"Authorization":       "Basic dGVzdDpwYXNzd29yZA==", // base64 of "test:password"
		"Cookie":              "session=abc123",
		"Proxy-Authorization": "Basic cHJveHk6c2VjcmV0", // base64 of "proxy:secret"
		"X-Goog-Api-Key":      "AIzaSyTestKey",
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		for headerName, expectedValue := range credentialHeaders {
			if request.Header.Get(headerName) != expectedValue {
				t.Errorf("Expected %s to be %q, got %q", headerName, expectedValue, request.Header.Get(headerName))
			}
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	resp, err := NewRequestBuilder().
		WithUsernameAndPassword("test", "password").
		WithCookie(credentialHeaders["Cookie"], server.URL).
		WithHeader("Proxy-Authorization", credentialHeaders["Proxy-Authorization"]).
		WithHeader("X-Goog-Api-Key", credentialHeaders["X-Goog-Api-Key"]).
		ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()

	if !strings.Contains(logs.String(), "Making outgoing request") {
		t.Fatalf("Expected the outgoing request to be logged, got:\n%s", logs.String())
	}
	for headerName, credential := range credentialHeaders {
		if strings.Contains(logs.String(), credential) {
			t.Errorf("Logs contain the %s value %q:\n%s", headerName, credential, logs.String())
		}
	}
	if redactedCount := strings.Count(logs.String(), "<redacted>"); redactedCount != len(credentialHeaders) {
		t.Errorf("Expected %d redacted headers, got %d:\n%s", len(credentialHeaders), redactedCount, logs.String())
	}
}

var urlSecrets = []string{"secret-password", "secret-token"}

// secretURL returns serverURL with a password in its userinfo and a token in its query.
func secretURL(serverURL string) string {
	return strings.Replace(serverURL, "://", "://user:secret-password@", 1) + "/feed.xml?token=secret-token"
}

func TestRequestBuilder_URLCredentialsNotLogged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Write([]byte("feed"))
	}))
	defer server.Close()

	var logs bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	responseHandler := NewResponseHandler(NewRequestBuilder().ExecuteRequest(secretURL(server.URL)))
	defer responseHandler.Close()

	if _, localizedError := responseHandler.ReadBody(1024); localizedError != nil {
		t.Fatalf("Expected no error, got %v", localizedError.Error())
	}

	for _, message := range []string{"Making outgoing request", "Request response"} {
		if !strings.Contains(logs.String(), message) {
			t.Fatalf("Expected %q in logs, got:\n%s", message, logs.String())
		}
	}
	for _, secret := range urlSecrets {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("Logs contain %q:\n%s", secret, logs.String())
		}
	}
}

func TestRequestBuilder_URLCredentialsNotInErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	serverURL := server.URL
	server.Close()

	_, err := NewRequestBuilder().ExecuteRequest(secretURL(serverURL))
	if err == nil {
		t.Fatal("Expected an error when the server is unreachable")
	}

	if !strings.Contains(err.Error(), "/feed.xml?token=xxxxx") {
		t.Errorf("Expected the error to contain the redacted URL, got %q", err)
	}
	for _, secret := range urlSecrets {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("Error contains %q: %v", secret, err)
		}
	}
}

func TestRequestBuilder_DefaultAcceptHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != defaultAcceptHeader {
			t.Errorf("Expected Accept to be '%s', got '%s'", defaultAcceptHeader, r.Header.Get("Accept"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_CustomAcceptHeaderNotOverridden(t *testing.T) {
	customAccept := "application/json"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != customAccept {
			t.Errorf("Expected Accept to be '%s', got '%s'", customAccept, r.Header.Get("Accept"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.WithHeader("Accept", customAccept).ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_WithTimeout(t *testing.T) {
	builder := NewRequestBuilder()
	builder = builder.WithTimeout(30 * time.Second)

	if builder.clientTimeout != 30*time.Second {
		t.Errorf("Expected timeout to be 30, got %d", builder.clientTimeout)
	}
}

func TestRequestBuilder_WithoutRedirects(t *testing.T) {
	// Create a redirect server
	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectServer.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirectServer.URL, http.StatusFound)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.WithoutRedirects().ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound {
		t.Errorf("Expected status code %d, got %d", http.StatusFound, resp.StatusCode)
	}
}

func TestRequestBuilder_Clone(t *testing.T) {
	original := NewRequestBuilder().WithHeader("X-Shared", "value")

	clone := original.Clone().WithoutRedirects()
	clone.WithHeader("X-Clone-Only", "value")

	if original.withoutRedirects {
		t.Error("Mutating the clone should not disable redirects on the original")
	}

	if original.headers.Get("X-Clone-Only") != "" {
		t.Error("Mutating the clone's headers should not affect the original")
	}

	if clone.headers.Get("X-Shared") != "value" {
		t.Error("Expected the clone to inherit the original headers")
	}

	if clone.clientTimeout != original.clientTimeout {
		t.Error("Expected the clone to inherit the original timeout")
	}
}

func TestRequestBuilder_DisableHTTP2(t *testing.T) {
	builder := NewRequestBuilder()
	builder = builder.DisableHTTP2(true)

	if !builder.disableHTTP2 {
		t.Error("Expected disableHTTP2 to be true")
	}
}

func TestRequestBuilder_IgnoreTLSErrors(t *testing.T) {
	builder := NewRequestBuilder()
	builder = builder.IgnoreTLSErrors(true)

	if !builder.ignoreTLSErrors {
		t.Error("Expected ignoreTLSErrors to be true")
	}
}

func TestRequestBuilder_WithoutCompression(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("Expected Accept-Encoding to be 'identity', got '%s'", r.Header.Get("Accept-Encoding"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.WithoutCompression().ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_WithCompression(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") != "br,gzip" {
			t.Errorf("Expected Accept-Encoding to be 'br,gzip', got '%s'", r.Header.Get("Accept-Encoding"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_ConnectionCloseHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Connection") != "close" {
			t.Errorf("Expected Connection to be 'close', got '%s'", r.Header.Get("Connection"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_WithCustomApplicationProxyURL(t *testing.T) {
	proxyURL, _ := url.Parse("http://proxy.example.com:8080")
	builder := NewRequestBuilder()
	builder = builder.WithCustomApplicationProxyURL(proxyURL)

	if builder.clientProxyURL != proxyURL {
		t.Error("Expected clientProxyURL to be set")
	}
}

func TestRequestBuilder_UseCustomApplicationProxyURL(t *testing.T) {
	builder := NewRequestBuilder()
	builder = builder.UseCustomApplicationProxyURL(true)

	if !builder.useClientProxy {
		t.Error("Expected useClientProxy to be true")
	}
}

func TestRequestBuilder_WithCustomFeedProxyURL(t *testing.T) {
	proxyURL := "http://feed-proxy.example.com:8080"
	builder := NewRequestBuilder()
	builder = builder.WithCustomFeedProxyURL(proxyURL)

	if builder.feedProxyURL != proxyURL {
		t.Errorf("Expected feedProxyURL to be '%s', got '%s'", proxyURL, builder.feedProxyURL)
	}
}

func TestRequestBuilder_ChainedMethods(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check multiple headers
		if r.Header.Get("User-Agent") != "TestAgent/1.0" {
			t.Errorf("Expected User-Agent to be 'TestAgent/1.0', got '%s'", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Cookie") != "test=value" {
			t.Errorf("Expected Cookie to be 'test=value', got '%s'", r.Header.Get("Cookie"))
		}
		if r.Header.Get("If-None-Match") != "etag123" {
			t.Errorf("Expected If-None-Match to be 'etag123', got '%s'", r.Header.Get("If-None-Match"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.
		WithUserAgent("TestAgent/1.0", "DefaultAgent/1.0").
		WithCookie("test=value", server.URL).
		WithETag("etag123").
		WithTimeout(10 * time.Second).
		ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_InvalidURL(t *testing.T) {
	builder := NewRequestBuilder()
	_, err := builder.ExecuteRequest("invalid-url")
	if err == nil {
		t.Error("Expected error for invalid URL")
	}
}

func TestRequestBuilder_RefusePrivateNetworkByDefault(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	_, err := builder.ExecuteRequest(server.URL)
	if err == nil {
		t.Fatal("Expected private network request to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for private network request: %v", err)
	}
}

func TestRequestBuilder_AllowPrivateNetworkWhenEnabled(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "1")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	resp, err := builder.ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("Expected private network request to succeed when enabled: %v", err)
	}
	defer resp.Body.Close()
}

func TestRequestBuilder_AllowPrivateConfiguredProxy(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	tests := []struct {
		name      string
		configure func(t *testing.T, builder *RequestBuilder, proxyURL string) *RequestBuilder
	}{
		{
			name: "application proxy",
			configure: func(t *testing.T, builder *RequestBuilder, proxyURL string) *RequestBuilder {
				t.Helper()

				parsedProxyURL, err := url.Parse(proxyURL)
				if err != nil {
					t.Fatalf("Unable to parse proxy URL: %v", err)
				}

				return builder.WithCustomApplicationProxyURL(parsedProxyURL).UseCustomApplicationProxyURL(true)
			},
		},
		{
			name: "proxy rotator",
			configure: func(t *testing.T, builder *RequestBuilder, proxyURL string) *RequestBuilder {
				t.Helper()

				rotator, err := proxyrotator.NewProxyRotator([]string{proxyURL})
				if err != nil {
					t.Fatalf("Unable to create proxy rotator: %v", err)
				}

				return builder.WithProxyRotator(rotator)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			targetURL := "http://feed.invalid/rss.xml"
			proxyRequests := make(chan string, 1)
			proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case proxyRequests <- r.URL.String():
				default:
				}

				w.WriteHeader(http.StatusOK)
			}))
			defer proxyServer.Close()

			builder := tt.configure(t, NewRequestBuilder(), proxyServer.URL)
			resp, err := builder.ExecuteRequest(targetURL)
			if err != nil {
				t.Fatalf("Expected private proxy request to succeed: %v", err)
			}
			defer resp.Body.Close()

			select {
			case gotURL := <-proxyRequests:
				if gotURL != targetURL {
					t.Fatalf("Expected proxy request URL to be %q, got %q", targetURL, gotURL)
				}
			default:
				t.Fatal("Expected request to be sent through the proxy")
			}
		})
	}
}

func TestRequestBuilder_RefusePrivateFeedProxyByDefault(t *testing.T) {
	configureFetcherPrivateNetworkOptions(t, "0", "0")

	proxyRequests := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case proxyRequests <- r.URL.String():
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	_, err := NewRequestBuilder().
		WithCustomFeedProxyURL(proxyServer.URL).
		ExecuteRequest("http://feed.invalid/rss.xml")
	if err == nil {
		t.Fatal("Expected private feed proxy request to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for private feed proxy request: %v", err)
	}

	select {
	case gotURL := <-proxyRequests:
		t.Fatalf("Expected private feed proxy to receive no request, got %q", gotURL)
	default:
	}
}

func TestRequestBuilder_AllowPrivateFeedProxyWhenEnabled(t *testing.T) {
	configureFetcherPrivateNetworkOptions(t, "0", "1")

	targetURL := "http://feed.invalid/rss.xml"
	proxyRequests := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case proxyRequests <- r.URL.String():
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	resp, err := NewRequestBuilder().
		WithCustomFeedProxyURL(proxyServer.URL).
		ExecuteRequest(targetURL)
	if err != nil {
		t.Fatalf("Expected private feed proxy request to succeed: %v", err)
	}
	defer resp.Body.Close()

	select {
	case gotURL := <-proxyRequests:
		if gotURL != targetURL {
			t.Fatalf("Expected proxy request URL to be %q, got %q", targetURL, gotURL)
		}
	default:
		t.Fatal("Expected request to be sent through the private feed proxy")
	}
}

func TestRequestBuilder_AllowPrivateEnvironmentProxy(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	targetURL := "http://feed.invalid/rss.xml"
	proxyRequests := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case proxyRequests <- r.URL.String():
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	t.Setenv("HTTP_PROXY", proxyServer.URL)

	resp, err := NewRequestBuilder().ExecuteRequest(targetURL)
	if err != nil {
		t.Fatalf("Expected request through the environment proxy to succeed: %v", err)
	}
	defer resp.Body.Close()

	select {
	case gotURL := <-proxyRequests:
		if gotURL != targetURL {
			t.Fatalf("Expected proxy request URL to be %q, got %q", targetURL, gotURL)
		}
	default:
		t.Fatal("Expected request to be sent through the environment proxy")
	}
}

func TestRequestBuilder_RefusePrivateNetworkWhenExcludedFromEnvironmentProxy(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	privateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer privateServer.Close()

	proxyRequests := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case proxyRequests <- r.URL.String():
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	t.Setenv("HTTP_PROXY", proxyServer.URL)
	t.Setenv("NO_PROXY", "feed.invalid")

	_, err := NewRequestBuilder().ExecuteRequest("http://feed.invalid/rss.xml")
	if err == nil {
		t.Fatal("Expected request excluded from the environment proxy to fail")
	}

	select {
	case gotURL := <-proxyRequests:
		t.Fatalf("Expected request to bypass the environment proxy, but the proxy received %q", gotURL)
	default:
	}
}

func TestRequestBuilder_AllowPrivateEnvironmentProxyOnRedirect(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	connectRequests := make(chan string, 1)
	httpsProxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case connectRequests <- r.Host:
		default:
		}

		http.Error(w, "tunneling is not supported by this test proxy", http.StatusBadGateway)
	}))
	defer httpsProxyServer.Close()

	httpProxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://secure.invalid/rss.xml", http.StatusFound)
	}))
	defer httpProxyServer.Close()

	t.Setenv("HTTP_PROXY", httpProxyServer.URL)
	t.Setenv("HTTPS_PROXY", httpsProxyServer.URL)

	if _, err := NewRequestBuilder().ExecuteRequest("http://feed.invalid/rss.xml"); err != nil {
		if strings.Contains(err.Error(), "refusing to access private network host") {
			t.Fatalf("Expected the proxy selected after the redirect to be reachable: %v", err)
		}
	}

	select {
	case gotHost := <-connectRequests:
		if gotHost != "secure.invalid:443" {
			t.Fatalf("Expected the HTTPS proxy to receive a CONNECT request for %q, got %q", "secure.invalid:443", gotHost)
		}
	default:
		t.Fatal("Expected the redirect to be sent through the HTTPS environment proxy")
	}
}

func TestRequestBuilder_RefuseDirectRedirectToEnvironmentProxyAddress(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	directRequests := make(chan string, 1)
	var proxyServer *httptest.Server
	proxyServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A proxied request carries an absolute URL, a direct request does not.
		if r.URL.IsAbs() {
			http.Redirect(w, r, proxyServer.URL+"/private", http.StatusFound)
			return
		}

		select {
		case directRequests <- r.URL.Path:
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	t.Setenv("HTTP_PROXY", proxyServer.URL)

	_, err := NewRequestBuilder().ExecuteRequest("http://feed.invalid/rss.xml")
	if err == nil {
		t.Fatal("Expected direct redirect to the environment proxy address to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for direct redirect to the environment proxy address: %v", err)
	}

	select {
	case gotPath := <-directRequests:
		t.Fatalf("Expected the environment proxy to receive no direct request, got %q", gotPath)
	default:
	}
}

func TestRequestBuilder_RefuseDirectRequestToEnvironmentProxyAddress(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	proxyRequests := make(chan string, 1)
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case proxyRequests <- r.URL.String():
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer proxyServer.Close()

	t.Setenv("HTTP_PROXY", proxyServer.URL)

	_, err := NewRequestBuilder().ExecuteRequest(proxyServer.URL + "/private")
	if err == nil {
		t.Fatal("Expected direct request to the environment proxy address to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for direct request to the environment proxy address: %v", err)
	}

	select {
	case gotURL := <-proxyRequests:
		t.Fatalf("Expected the environment proxy to receive no request, got %q", gotURL)
	default:
	}
}

func TestRequestBuilder_RefuseDirectRedirectFromEnvironmentProxyToPrivateNetwork(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	privateRequests := make(chan string, 1)
	privateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case privateRequests <- r.URL.Path:
		default:
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer privateServer.Close()

	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, privateServer.URL+"/private", http.StatusFound)
	}))
	defer proxyServer.Close()

	t.Setenv("HTTP_PROXY", proxyServer.URL)

	_, err := NewRequestBuilder().ExecuteRequest("http://feed.invalid/rss.xml")
	if err == nil {
		t.Fatal("Expected direct redirect to a private network host to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for direct redirect to a private network host: %v", err)
	}

	select {
	case gotPath := <-privateRequests:
		t.Fatalf("Expected the private server to receive no request, got %q", gotPath)
	default:
	}
}

func TestRequestBuilder_RefusePrivateNetworkOnRedirect(t *testing.T) {
	configureFetcherAllowPrivateNetworksOption(t, "0")

	// Target server on a loopback address (private).
	privateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer privateServer.Close()

	// Redirector that sends the client to the private server.
	// Because the Control callback checks the IP at connection time, the
	// redirect target is also validated (unlike a pre-flight DNS check).
	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, privateServer.URL, http.StatusFound)
	}))
	defer redirectServer.Close()

	builder := NewRequestBuilder()
	_, err := builder.ExecuteRequest(redirectServer.URL)
	if err == nil {
		t.Fatal("Expected redirect to private network to be rejected")
	}

	if !strings.Contains(err.Error(), "refusing to access private network host") {
		t.Fatalf("Unexpected error for redirected private network request: %v", err)
	}
}

func TestRequestBuilder_TimeoutConfiguration(t *testing.T) {
	// Create a slow server that blocks until the client disconnects, so
	// server.Close() does not have to wait for a fixed sleep to elapse.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	builder := NewRequestBuilder()
	start := time.Now()
	_, err := builder.WithTimeout(100 * time.Millisecond).ExecuteRequest(server.URL)
	duration := time.Since(start)

	if err == nil {
		t.Error("Expected timeout error")
	}

	// Should timeout around 100ms, allow some margin
	if duration > 500*time.Millisecond {
		t.Errorf("Expected timeout around 100ms, took %v", duration)
	}
}

func configureFetcherAllowPrivateNetworksOption(t *testing.T, value string) {
	configureFetcherPrivateNetworkOptions(t, value, "0")
}

func configureFetcherPrivateNetworkOptions(t *testing.T, privateNetworks, privateFeedProxy string) {
	t.Helper()

	t.Setenv("FETCHER_ALLOW_PRIVATE_NETWORKS", privateNetworks)
	t.Setenv("FETCHER_ALLOW_PRIVATE_FEED_PROXY", privateFeedProxy)

	configParser := config.NewConfigParser()
	parsedOptions, err := configParser.ParseEnvironmentVariables()
	if err != nil {
		t.Fatalf("Unable to configure test options: %v", err)
	}

	previousOptions := config.Opts
	config.Opts = parsedOptions
	t.Cleanup(func() {
		config.Opts = previousOptions
	})
}

// generateSelfSignedCert returns a PEM-encoded ECDSA certificate and key that
// is its own issuer, usable as a client certificate, a server certificate for
// 127.0.0.1, and the CA that verifies both.
func generateSelfSignedCert(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("unable to generate key: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "miniflux-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("unable to create certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("unable to marshal key: %v", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func TestRequestBuilder_WithClientCertificate(t *testing.T) {
	certPEM, keyPEM := generateSelfSignedCert(t)

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(certPEM) {
		t.Fatal("unable to build client CA pool")
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	server.TLS = &tls.Config{
		ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs:  caPool,
	}
	server.StartTLS()
	defer server.Close()

	// Without a client certificate the mutual-TLS handshake must fail.
	if _, err := NewRequestBuilder().IgnoreTLSErrors(true).ExecuteRequest(server.URL); err == nil {
		t.Fatal("expected request without client certificate to fail")
	}

	// With the matching client certificate the request must succeed.
	resp, err := NewRequestBuilder().
		IgnoreTLSErrors(true).
		WithClientCertificate(string(certPEM), string(keyPEM)).
		ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("expected request with client certificate to succeed, got: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

func TestRequestBuilder_WithCACertificate(t *testing.T) {
	certPEM, keyPEM := generateSelfSignedCert(t)

	serverCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("unable to load server certificate: %v", err)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{serverCert}}
	server.StartTLS()
	defer server.Close()

	// Without trusting the CA the server certificate is rejected.
	if _, err := NewRequestBuilder().ExecuteRequest(server.URL); err == nil {
		t.Fatal("expected request without trusted CA to fail")
	}

	// Trusting the CA that signed the server certificate must succeed.
	resp, err := NewRequestBuilder().
		WithCACertificate(string(certPEM)).
		ExecuteRequest(server.URL)
	if err != nil {
		t.Fatalf("expected request with trusted CA to succeed, got: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

func TestRequestBuilder_RejectsIncompleteClientCertificate(t *testing.T) {
	certPEM, keyPEM := generateSelfSignedCert(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	for _, tt := range []struct {
		name string
		cert string
		key  string
	}{
		{name: "certificate only", cert: string(certPEM)},
		{name: "key only", key: string(keyPEM)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := NewRequestBuilder().WithClientCertificate(tt.cert, tt.key).ExecuteRequest(server.URL)
			if err == nil {
				resp.Body.Close()
				t.Fatal("expected request to reject an incomplete client key pair")
			}
		})
	}
}

func TestSystemRootsWithCustomCAs(t *testing.T) {
	certPEM, _ := generateSelfSignedCert(t)
	expectedRoots, err := x509.SystemCertPool()
	if err != nil {
		t.Fatal(err)
	}
	if !expectedRoots.AppendCertsFromPEM(certPEM) {
		t.Fatal("unable to append the test root")
	}

	_, customCAs, err := parseTLSCertificates("", "", string(certPEM))
	if err != nil {
		t.Fatal(err)
	}
	roots, err := systemRootsWithCustomCAs(customCAs)
	if err != nil {
		t.Fatal(err)
	}
	if !roots.Equal(expectedRoots) {
		t.Fatal("expected the system roots and the custom CA")
	}
}

func TestValidateTLSCertificates(t *testing.T) {
	cert, key := generateSelfSignedCert(t)
	otherCert, otherKey := generateSelfSignedCert(t)
	for _, tt := range []struct {
		name    string
		cert    string
		key     string
		ca      string
		wantErr bool
	}{
		{name: "optional"},
		{name: "valid credentials and CA bundle", cert: string(cert), key: string(key), ca: string(cert) + string(otherCert)},
		{name: "certificate only", cert: string(cert), wantErr: true},
		{name: "key only", key: string(key), wantErr: true},
		{name: "mismatched key", cert: string(cert), key: string(otherKey), wantErr: true},
		{name: "invalid client certificate PEM", cert: "invalid PEM", key: string(key), wantErr: true},
		{name: "invalid private key PEM", cert: string(cert), key: "invalid PEM", wantErr: true},
		{name: "invalid CA PEM", ca: "invalid PEM", wantErr: true},
		{name: "invalid trailing CA PEM", ca: string(cert) + "invalid PEM", wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateTLSCertificates(tt.cert, tt.key, tt.ca); (err != nil) != tt.wantErr {
				t.Fatalf("unexpected TLS certificate validation result: %v", err)
			}
		})
	}
}
