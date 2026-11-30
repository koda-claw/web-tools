package search

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestDeepSeekEngine(t *testing.T, handler http.HandlerFunc) *deepSeekSearchEngine {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	cfg := config.DefaultConfig().Providers["deepseek"]
	cfg.Search.URL = server.URL + "/v1/tools/search"
	engine := newDeepSeekSearchEngine("deepseek", cfg, "test-key")
	engine.client.Transport = server.Client().Transport
	return engine
}

func TestDeepSeekRequestAndNormalizedResults(t *testing.T) {
	engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/tools/search", r.URL.Path)
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, map[string]any{"query": "DeepSeek site:example.com lang:en", "count": float64(2)}, body)
		fmt.Fprint(w, `{"results":[
			{"title":"DeepSeek", "url":"https://example.com/docs#intro", "snippet":"Short", "date":"2026-11-13T00:00:00Z"},
			{"title":"Example", "url":"https://other.example/", "summary":"Long", "date":null}
		]}`)
	})
	results, err := engine.Query("DeepSeek site:example.com", SearchOptions{Locale: "en-US", Limit: 2})
	require.NoError(t, err)
	items := normalizeResults(results, engine.Name(), SearchOptions{IncludeDomains: []string{"example.com"}})
	require.Equal(t, []SearchResult{{
		Rank: 1, Title: "DeepSeek", URL: "https://example.com/docs", Snippet: "Short", Source: "example.com", Engines: []string{"deepseek"}, PublishedDate: "2026-11-13T00:00:00Z",
	}}, items)
	require.Len(t, results, 2)
	assert.Equal(t, "Long", results[1].Snippet)
	assert.Empty(t, results[1].Extra)
}

func TestDeepSeekEmptyAndMalformedResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		ok   bool
	}{
		{"empty", `{"results":[]}`, true},
		{"missing", `{}`, false},
		{"null", `{"results":null}`, false},
		{"trailing", `{"results":[]} trailing`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.body)
			})
			results, err := engine.Query("DeepSeek", SearchOptions{Limit: 1})
			if tc.ok {
				require.NoError(t, err)
				assert.NotNil(t, results)
				assert.Empty(t, results)
				return
			}
			require.ErrorContains(t, err, "invalid DeepSeek Search API response")
		})
	}
}

func TestDeepSeekStatusErrors(t *testing.T) {
	for _, status := range []int{400, 401, 402, 429, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"message":"test-key"}}`)
			})
			_, err := engine.Query("DeepSeek", SearchOptions{Limit: 1})
			var appErr *apperrors.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, fmt.Sprint(status), appErr.Context["status_code"])
			assert.NotContains(t, err.Error(), "test-key")
			if status == 429 {
				assert.ErrorIs(t, err, ErrRateLimited)
			} else {
				assert.NotErrorIs(t, err, ErrRateLimited)
			}
		})
	}
}

func TestDeepSeekTimeout(t *testing.T) {
	engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	})
	engine.client.Timeout = 50 * time.Millisecond
	_, err := engine.Query("DeepSeek", SearchOptions{Limit: 1})
	var appErr *apperrors.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "network", appErr.Category)
	assert.Contains(t, appErr.Detail, "timed out")
}

func TestDeepSeekQueryValidation(t *testing.T) {
	now := time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC)
	query, err := deepSeekQuery(" 深度求索 ", SearchOptions{Locale: "zh-CN", TimeRange: "week"}, now)
	require.NoError(t, err)
	assert.Equal(t, "深度求索 lang:zh after:2026-11-23", query)
	_, err = deepSeekQuery(strings.Repeat("中", 128), SearchOptions{}, now)
	require.NoError(t, err)
	for _, tc := range []struct {
		query string
		opts  SearchOptions
	}{
		{" ", SearchOptions{}},
		{strings.Repeat("中", 129), SearchOptions{}},
		{strings.Repeat("中", 128), SearchOptions{Locale: "zh-CN"}},
		{"DeepSeek", SearchOptions{Category: "images"}},
	} {
		_, err = deepSeekQuery(tc.query, tc.opts, now)
		require.Error(t, err)
	}
	cfg := config.DefaultConfig().Providers["deepseek"]
	engine := newDeepSeekSearchEngine("deepseek", cfg, "test-key")
	for _, limit := range []int{0, 51} {
		_, err = engine.Query("DeepSeek", SearchOptions{Limit: limit})
		require.ErrorContains(t, err, "invalid DeepSeek search limit")
	}
}

func TestDeepSeekProviderSelection(t *testing.T) {
	cfg := config.DefaultConfig()
	assert.NotContains(t, cfg.Search.DefaultProviderChain, "deepseek")
	registry, err := provider.NewRegistry(cfg.Providers)
	require.NoError(t, err)
	t.Setenv("DEEPSEEK_API_KEY", "")
	_, err = registry.Get("deepseek", provider.CapabilitySearch)
	require.ErrorContains(t, err, "DEEPSEEK_API_KEY")
	resolved, attempts, err := registry.ResolveChain([]string{"deepseek"}, provider.CapabilitySearch)
	require.NoError(t, err)
	assert.Empty(t, resolved)
	require.Len(t, attempts, 1)
	assert.Equal(t, provider.AttemptStatusNotConfigured, attempts[0].Status)

	t.Setenv("DEEPSEEK_API_KEY", "test-key")
	p, err := registry.Get("deepseek", provider.CapabilitySearch)
	require.NoError(t, err)
	engines, _ := enginesForProviders(nil, []provider.Provider{p})
	require.Len(t, engines, 1)
	assert.Equal(t, "deepseek", engines[0].Name())
	require.NoError(t, engines[0].HealthCheck())
	readerProvider, err := registry.Get("deepseek", provider.CapabilityReader)
	require.NoError(t, err)
	require.Equal(t, "https://api.deepseek.com/v1/tools/fetch", readerProvider.Config.Reader.URL)
	assert.NotContains(t, cfg.Reader.DefaultProviderChain, "deepseek")
}
