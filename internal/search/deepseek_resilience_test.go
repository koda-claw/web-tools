package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchCacheSeparatesDeepSeekEndpointsAndCredentials(t *testing.T) {
	var calls atomic.Int32
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		result := map[string]string{"title": r.URL.Path + " " + r.Header.Get("Authorization"), "url": "https://example.com/result"}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{result}}))
	}))
	defer gateway.Close()
	oldTransport := http.DefaultTransport
	http.DefaultTransport = gateway.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	cfg := config.DefaultConfig()
	const id = "deepseek-newapi"
	p := cfg.Providers["deepseek"]
	p.AuthEnv, p.EnabledIfEnv = "TEST_SEARCH_GATEWAY_KEY", "TEST_SEARCH_GATEWAY_KEY"
	p.Search = &config.ProviderEndpointConfig{URL: gateway.URL + "/one"}
	cfg.Providers[id] = p
	s := NewSearchWithConfig(cfg)
	s.cache, s.cooldowns = newTestSearchCache(), newSearchCooldowns(time.Minute)

	check := func(wantTitle string, wantCalls int32) {
		t.Helper()
		result, err := s.Do("cache isolation", SearchOptions{Provider: id})
		require.NoError(t, err)
		require.Len(t, result.Results, 1)
		assert.Equal(t, wantTitle, result.Results[0].Title)
		assert.Equal(t, wantCalls, calls.Load())
	}
	t.Setenv(p.AuthEnv, "key-one")
	check("/one Bearer key-one", 1)
	check("/one Bearer key-one", 1)
	p.Search = &config.ProviderEndpointConfig{URL: gateway.URL + "/two"}
	s.providers[id] = p
	check("/two Bearer key-one", 2)
	t.Setenv(p.AuthEnv, "key-two")
	check("/two Bearer key-two", 3)
	t.Setenv(p.AuthEnv, "")
	_, err := s.Do("cache isolation", SearchOptions{Provider: id})
	require.ErrorContains(t, err, "provider auth is not configured")
	assert.Equal(t, int32(3), calls.Load())
}

func TestSearchCacheBoundsAndPrunesExpiredEntries(t *testing.T) {
	s := &Search{cache: newTestSearchCache()}
	s.cache.entries["expired"] = searchCacheEntry{cachedAt: time.Now().Add(-2 * s.cache.cacheTTL)}
	s.setCached("first", &SearchResponse{Query: "first"})
	assert.NotContains(t, s.cache.entries, "expired")
	s.cache.entries["first"] = searchCacheEntry{cachedAt: time.Now().Add(-s.cache.cacheTTL / 2)}
	for i := range searchCacheMaxEntries {
		key := fmt.Sprint(i)
		s.setCached(key, &SearchResponse{Query: key})
	}
	assert.Len(t, s.cache.entries, searchCacheMaxEntries)
	assert.NotContains(t, s.cache.entries, "first")
	assert.Contains(t, s.cache.entries, fmt.Sprint(searchCacheMaxEntries-1))
}

func TestDeepSeekSearchCancellationStopsRequestAndFallback(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(5 * time.Second):
		}
	})
	fallback := &mockEngine{name: "duckduckgo"}
	s := makeTestSearch(engine, fallback)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := s.DoContext(ctx, "cancel me", SearchOptions{Engine: "auto", NoCache: true})
		finished <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("上游没有收到搜索请求")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("上游没有收到取消信号")
	}
	select {
	case err := <-finished:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("取消后搜索未返回")
	}
	assert.Zero(t, fallback.queryCount)
}

func TestDeepSeekSearchDropsUnusableURLs(t *testing.T) {
	engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[null,{"url":"javascript:bad"},{"url":"https://user:password@example.com/"},{"title":"valid","url":" https://example.com/article "}]}`)
	})
	result, err := engine.Query("mixed results", SearchOptions{Limit: 1})
	require.NoError(t, err)
	require.Equal(t, []RawResult{{Title: "valid", URL: "https://example.com/article"}}, result)

	invalid := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[null,{"url":"not a URL"}]}`)
	})
	_, err = invalid.Query("broken upstream", SearchOptions{Limit: 1})
	require.ErrorContains(t, err, "no results contain usable HTTP(S) URLs")
}
