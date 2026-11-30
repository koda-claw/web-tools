package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGatewaySettingsAndCredentialsUpdateCatalog(t *testing.T) {
	isolatedHome(t)
	for _, key := range []string{"NEWAPI_API_KEY", "DEEPSEEK_API_KEY"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	const credential = "fixture-only-secret"
	server := NewServer(Options{})
	path := config.UserConfigPath()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte(`{"extra_section":{"keep":true},"search":{"default_provider_chain":["duckduckgo"]}}`), 0600))

	setup := map[string]any{"search_url": "https://gateway.example/v1/tools/search"}
	body := requestJSON(t, server, http.MethodPost, "/api/setup/gateway", setup)
	assert.NotContains(t, body, "gateway.example")
	catalog := requestJSON(t, server, http.MethodGet, "/api/providers", nil)
	assert.Contains(t, catalog, `"id":"deepseek-newapi","status":"auth_missing"`)
	assert.Equal(t, 1, strings.Count(catalog, `"id":"deepseek-newapi"`))

	for _, key := range []string{"NEWAPI_API_KEY", "DEEPSEEK_API_KEY"} {
		body = requestJSON(t, server, http.MethodPost, "/api/env", map[string]any{"key": key, "value": credential})
		assert.NotContains(t, body, credential)
		assert.Contains(t, body, `"restart_required":false`)
	}
	catalog = requestJSON(t, server, http.MethodGet, "/api/providers", nil)
	assert.Equal(t, 2, strings.Count(catalog, `"id":"deepseek","status":"ready"`))
	assert.Equal(t, 1, strings.Count(catalog, `"id":"deepseek-newapi","status":"ready"`))
	assert.NotContains(t, catalog, credential)

	setup["fetch_url"] = "https://gateway.example/v1/tools/fetch"
	assert.Equal(t, http.StatusBadRequest, request(t, server, http.MethodPost, "/api/setup/gateway", setup).Code)
	setup["replace"] = true
	requestJSON(t, server, http.MethodPost, "/api/setup/gateway", setup)
	catalog = requestJSON(t, server, http.MethodGet, "/api/providers", nil)
	assert.Equal(t, 2, strings.Count(catalog, `"id":"deepseek-newapi","status":"ready"`))
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"duckduckgo"}, cfg.Search.DefaultProviderChain)
	assert.Equal(t, []string{"builtin-reader"}, cfg.Reader.DefaultProviderChain)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"extra_section"`)
	assert.NotContains(t, string(data), credential)

	body = requestJSON(t, server, http.MethodPost, "/api/env", map[string]any{"key": "NEWAPI_API_KEY", "value": "rotated-fixture", "force": true})
	assert.Contains(t, body, `"restart_required":true`)
	assert.NotContains(t, body, "rotated-fixture")
}

func TestGatewaySettingsRejectInvalidEndpointsAndOverrides(t *testing.T) {
	dir := isolatedHome(t)
	server := NewServer(Options{})
	for _, payload := range []map[string]any{
		{},
		{"search_url": "http://gateway.example/v1/tools/search"},
		{"search_url": "https://gateway.example/v1/tools/search?token=not-for-output"},
		{"search_url": "https://gateway.example/v1/tools/fetch"},
		{"search_url": "https://a.example/v1/tools/search", "fetch_url": "https://b.example/v1/tools/fetch"},
	} {
		rr := request(t, server, http.MethodPost, "/api/setup/gateway", payload)
		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.NotContains(t, rr.Body.String(), "not-for-output")
	}
	assert.NoFileExists(t, config.UserConfigPath())

	const override = `{"providers":{"deepseek-newapi":{"type":"deepseek","capabilities":["search"],"search":{"url":"https://project.example/v1/tools/search"}}}}`
	project := filepath.Join(dir, "web-tools.json")
	require.NoError(t, os.WriteFile(project, []byte(override), 0600))
	rr := request(t, server, http.MethodPost, "/api/setup/gateway", map[string]any{"fetch_url": "https://gateway.example/v1/tools/fetch", "replace": true})
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "managed by an override")
	assert.NoFileExists(t, config.UserConfigPath())
}

func TestSettingsRejectUntrustedWrites(t *testing.T) {
	isolatedHome(t)
	server := NewServer(Options{})
	for _, tc := range []struct {
		host, contentType, origin string
	}{
		{"localhost", "text/plain", ""},
		{"localhost", "application/json", "https://other.example"},
		{"other.example", "application/json", "http://other.example"},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/api/setup/gateway", strings.NewReader(`{"search_url":"https://gateway.example/v1/tools/search"}`))
		req.Header.Set("Content-Type", tc.contentType)
		req.Header.Set("Origin", tc.origin)
		rr := httptest.NewRecorder()
		server.routes().ServeHTTP(rr, req)
		assert.Equal(t, http.StatusForbidden, rr.Code, "host: %s, origin: %s", tc.host, tc.origin)
	}
	assert.NoFileExists(t, config.UserConfigPath())
}
