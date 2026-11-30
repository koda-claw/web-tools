package reader

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekFetchRequestAndMarkdown(t *testing.T) {
	const target = "https://example.com/article?language=en"
	const markdown = "# Example\n\nA [link](https://example.com) in Markdown."
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/tools/fetch", r.URL.Path)
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, map[string]string{"url": target}, body)
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"title": "Example", "content": markdown}))
	}))
	defer server.Close()
	result, err := fetchDeepSeek(context.Background(), server.Client(), "deepseek", server.URL+"/v1/tools/fetch", "DEEPSEEK_API_KEY", "token", target+"#section")
	require.NoError(t, err)
	assert.Equal(t, &ProviderReadResult{Title: "Example", URL: target, Content: markdown}, result)
}

func TestDeepSeekFetchErrors(t *testing.T) {
	for _, tc := range []struct {
		name, category, body string
		status               int
	}{
		{"unauthorized", "engine", `{"error":{"message":"token"}}`, 401},
		{"payment", "engine", `{}`, 402},
		{"blocked", "engine", `{}`, 403},
		{"not_found", "engine", `{}`, 404},
		{"rate_limited", "engine", `{}`, 429},
		{"unavailable", "engine", `{}`, 503},
		{"empty", "extract", `{"content":"  "}`, 200},
		{"malformed", "engine", `{"title":"Missing body"}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			_, err := fetchDeepSeek(context.Background(), server.Client(), "deepseek-newapi", server.URL, "NEWAPI_API_KEY", "token", "https://example.com")
			var appErr *apperrors.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, tc.category, appErr.Category)
			if tc.status != 200 {
				assert.Equal(t, fmt.Sprint(tc.status), appErr.Context["status_code"])
			}
			assert.NotContains(t, err.Error(), `"message":"token"`)
		})
	}
}

func TestDeepSeekFetchTimeout(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 50 * time.Millisecond
	_, err := fetchDeepSeek(context.Background(), client, "deepseek", server.URL, "DEEPSEEK_API_KEY", "token", "https://example.com")
	var appErr *apperrors.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "network", appErr.Category)
	assert.Equal(t, "request timed out", appErr.Detail)
}

func TestDeepSeekFetchDoesNotFollowRedirect(t *testing.T) {
	const token = "offline-redirect-token"
	var upstreamCalls, redirectCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/tools/fetch":
			upstreamCalls.Add(1)
			assert.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
			http.Redirect(w, r, "/redirect-target", http.StatusTemporaryRedirect)
		case "/redirect-target":
			redirectCalls.Add(1)
			assert.Empty(t, r.Header.Get("Authorization"), "the redirect destination must not receive credentials")
			fmt.Fprint(w, `{"content":"redirected content"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previousTransport := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })

	t.Setenv("NEWAPI_API_KEY", token)
	selected := provider.Provider{ID: "deepseek-newapi", Config: config.ProviderConfig{
		Type: "deepseek", AuthEnv: "NEWAPI_API_KEY",
		Reader: &config.ProviderEndpointConfig{URL: server.URL + "/v1/tools/fetch"},
	}}
	result, err := ReadWithProvider(context.Background(), selected, "https://example.com/", 5)
	assert.Nil(t, result)
	assert.EqualValues(t, 1, upstreamCalls.Load())
	assert.Zero(t, redirectCalls.Load())
	var appErr *apperrors.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "307", appErr.Context["status_code"])
	assert.NotContains(t, appErr.Error(), token)
}

func TestDeepSeekFetchResponseSizeLimit(t *testing.T) {
	const prefix, suffix = `{"title":"Fixture","content":"`, `"}`
	for _, tc := range []struct {
		name      string
		bodyBytes int
		wantError bool
	}{
		{name: "accepts limit", bodyBytes: deepSeekMaxFetchResponseBytes},
		{name: "rejects one byte over limit", bodyBytes: deepSeekMaxFetchResponseBytes + 1, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contentBytes := tc.bodyBytes - len(prefix) - len(suffix)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, prefix, strings.Repeat("a", contentBytes), suffix)
			}))
			defer server.Close()

			result, err := fetchDeepSeek(context.Background(), server.Client(), "deepseek", server.URL, "DEEPSEEK_API_KEY", "token", "https://example.com/")
			if tc.wantError {
				require.ErrorContains(t, err, "invalid DeepSeek Fetch API response")
				assert.Nil(t, result)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "Fixture", result.Title)
			assert.Len(t, result.Content, contentBytes)
		})
	}
}

func TestDeepSeekFetchRejectsInvalidInputsBeforeRequest(t *testing.T) {
	ctx := context.Background()
	client := &http.Client{Timeout: time.Second}
	for _, target := range []string{"http://", "file:///tmp/index.html", "https://username:password@example.com", ":"} {
		_, err := fetchDeepSeek(ctx, client, "deepseek", "https://example.com/fetch", "DEEPSEEK_API_KEY", "token", target)
		require.ErrorContains(t, err, "invalid DeepSeek Fetch URL")
		assert.NotContains(t, err.Error(), "password")
	}
	_, err := fetchDeepSeek(ctx, client, "deepseek", "http://example.com/fetch", "DEEPSEEK_API_KEY", "token", "https://example.com")
	require.ErrorContains(t, err, "invalid DeepSeek Fetch endpoint")
	_, err = fetchDeepSeek(ctx, client, "deepseek", "https://example.com/fetch", "DEEPSEEK_API_KEY", " ", "https://example.com")
	require.ErrorContains(t, err, "DeepSeek Fetch API key is missing")
	_, err = ReadWithProvider(ctx, provider.Provider{ID: "deepseek", Config: config.ProviderConfig{Type: "deepseek"}}, "https://example.com", 15)
	require.ErrorContains(t, err, "DeepSeek Fetch endpoint is missing")
}
