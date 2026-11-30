package search

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekCooldownUsesUpstreamOrigin(t *testing.T) {
	var firstCalls, secondCalls atomic.Int32
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstCalls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{}`)
	}))
	defer first.Close()
	second := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondCalls.Add(1)
		fmt.Fprint(w, `{"results":[{"title":"second gateway","url":"https://example.com/result"}]}`)
	}))
	defer second.Close()
	transport := http.DefaultTransport
	http.DefaultTransport = first.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = transport })

	const providerID = "deepseek-newapi"
	const aliasID = "deepseek-newapi-alias"
	const authEnv = "TEST_SEARCH_COOLDOWN_KEY"
	t.Setenv(authEnv, "original-token")
	cfg := config.DefaultConfig()
	p := cfg.Providers["deepseek"]
	p.AuthEnv, p.EnabledIfEnv = authEnv, authEnv
	p.Search = &config.ProviderEndpointConfig{URL: first.URL + "/v1/tools/search"}
	cfg.Providers[providerID] = p
	alias := p
	alias.Search = &config.ProviderEndpointConfig{URL: first.URL + "/alternate/search"}
	cfg.Providers[aliasID] = alias

	s := NewSearchWithConfig(cfg)
	s.cooldowns = newSearchCooldowns(time.Minute)
	opts := SearchOptions{Provider: providerID, NoCache: true}
	_, err := s.Do("cooldown isolation", opts)
	require.ErrorIs(t, err, ErrRateLimited)
	require.ErrorContains(t, err, "HTTP 429")

	t.Setenv(authEnv, "rotated-token")
	_, err = s.Do("cooldown isolation", opts)
	require.ErrorIs(t, err, ErrRateLimited)
	require.ErrorContains(t, err, "cooling down")
	_, err = s.Do("cooldown isolation", SearchOptions{Provider: aliasID, NoCache: true})
	require.ErrorIs(t, err, ErrRateLimited)
	require.ErrorContains(t, err, aliasID+" is cooling down")
	assert.EqualValues(t, 1, firstCalls.Load())

	p.Search = &config.ProviderEndpointConfig{URL: second.URL + "/v1/tools/search"}
	s.providers[providerID] = p
	resp, err := s.Do("cooldown isolation", opts)
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "second gateway", resp.Results[0].Title)
	assert.EqualValues(t, 1, secondCalls.Load())

	_, err = s.Do("cooldown isolation", SearchOptions{Provider: aliasID, NoCache: true})
	require.ErrorContains(t, err, "cooling down")
	assert.EqualValues(t, 1, firstCalls.Load())
}

func TestSearchSuccessDoesNotClearConcurrentCooldown(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	engine := newTestDeepSeekEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
			fmt.Fprint(w, `{"results":[{"title":"first","url":"https://example.com/result"}]}`)
			return
		}
		w.WriteHeader(http.StatusTooManyRequests)
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	s := makeTestSearch(engine)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := SearchOptions{Engine: engine.Name(), NoCache: true}
	finished := make(chan error, 1)
	go func() {
		_, err := s.DoContext(ctx, "in flight", opts)
		finished <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("首个请求没有到达上游")
	}
	_, err := s.DoContext(ctx, "rate limited", opts)
	require.ErrorContains(t, err, "HTTP 429")
	close(release)
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("首个请求未能完成")
	}
	_, err = s.DoContext(ctx, "after success", opts)
	require.ErrorContains(t, err, "cooling down")
	assert.EqualValues(t, 2, calls.Load())
}

func TestSearchCooldownKeyNormalizesOrigin(t *testing.T) {
	first := &deepSeekSearchEngine{id: "one", endpoint: "https://user:secret@EXAMPLE.com./v1?token=secret#section"}
	alias := &mcpSearchEngine{id: "two", endpoint: "https://example.com:443/mcp"}
	assert.Equal(t, searchCooldownKey(first), searchCooldownKey(alias))
	assert.NotContains(t, searchCooldownKey(first), "secret")
	assert.NotEqual(t, searchCooldownKey(first), searchCooldownKey(&deepSeekSearchEngine{id: "one", endpoint: "https://example.com:8443/v1"}))
	assert.Equal(t, "engine:offline", searchCooldownKey(&mockEngine{name: "offline"}))
}

func TestSearchCooldownPrunesExpiredOriginsOnMark(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := newSearchCooldowns(time.Minute)
	c.now = func() time.Time { return clock }
	c.mark("origin:previous")
	clock = clock.Add(time.Minute)
	c.mark("origin:current")
	assert.NotContains(t, c.until, "origin:previous")
	assert.Contains(t, c.until, "origin:current")
}
