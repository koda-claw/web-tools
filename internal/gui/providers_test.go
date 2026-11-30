package gui

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProviderCatalogUsesRuntimeConfig(t *testing.T) {
	isolatedHome(t)
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("GUI_TEST_NEWAPI_KEY", "offline-secret-value")
	t.Setenv("GUI_TEST_AUTO_GATE", "")
	require.NoError(t, os.WriteFile("web-tools.json", []byte(`{
	  "providers": {
	    "deepseek-newapi": {
	      "type":"deepseek", "auth_env":"GUI_TEST_NEWAPI_KEY", "enabled_if_env":"GUI_TEST_AUTO_GATE",
	      "capabilities":["search", "search"], "search":{"url":"https://private-gateway.example/v1/tools/search"}
	    },
	    "fetch-only": {
	      "type":"deepseek", "auth_env":"GUI_TEST_NEWAPI_KEY",
	      "capabilities":["reader"], "reader":{"url":"https://private-gateway.example/v1/tools/fetch"}
	    },
	    "missing-fetch-endpoint": {
	      "type":"deepseek", "auth_env":"GUI_TEST_NEWAPI_KEY", "capabilities":["reader"]
	    },
	    "unimplemented": {"type":"unknown", "capabilities":["search", "reader"]}
	  }
	}`), 0600))

	body := requestJSON(t, NewServer(Options{}), http.MethodGet, "/api/providers", nil)
	var data providerCatalog
	require.NoError(t, json.Unmarshal([]byte(body), &data))
	require.True(t, data.OK)
	assert.Equal(t, []providerChoice{
		{ID: "baidu", Status: "ready"},
		{ID: "bing", Status: "ready"},
		{ID: "deepseek", Status: "auth_missing"},
		{ID: "deepseek-newapi", Status: "ready"},
		{ID: "duckduckgo", Status: "ready"},
		{ID: "searxng", Status: "ready"},
		{ID: "sogou", Status: "ready"},
	}, data.Search)
	assert.Equal(t, []providerChoice{
		{ID: "builtin-reader", Status: "ready"},
		{ID: "deepseek", Status: "auth_missing"},
		{ID: "fetch-only", Status: "ready"},
		{ID: "missing-fetch-endpoint", Status: "invalid_config"},
	}, data.Reader)
	assert.NotContains(t, body, "offline-secret-value")
	assert.NotContains(t, body, "GUI_TEST_NEWAPI_KEY")
	assert.NotContains(t, body, "private-gateway.example")
}
