package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/koda-claw/web-tools/internal/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerBindsLocalHealthz(t *testing.T) {
	dir := isolatedHome(t)
	server := NewServer(Options{Version: "test", Host: "127.0.0.1", Port: 0, SkillDir: filepath.Join(dir, "skills"), NoOpen: true})
	require.NoError(t, server.Start())
	defer server.Shutdown(context.Background())

	assert.Contains(t, server.URL(), "127.0.0.1:")
	resp, err := http.Get(server.URL() + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestStatusDoesNotLeakSecret(t *testing.T) {
	dir := isolatedHome(t)
	t.Setenv("ZHIPU_APIKEY", "super-secret-token")
	cfg := &config.EditableConfig{}
	config.AddBigModelProvider(cfg, "ZHIPU_APIKEY", false, false)
	require.NoError(t, config.SaveEditableConfig(config.UserConfigPath(), cfg))

	body := requestJSON(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodGet, "/api/status", nil)

	assert.Contains(t, body, `"auth_configured":true`)
	assert.NotContains(t, body, "super-secret-token")
}

func TestGUIUsesProviderCatalogForBothForms(t *testing.T) {
	data, err := fs.ReadFile(embeddedAssets, "assets/index.html")
	require.NoError(t, err)
	html := string(data)

	assert.Contains(t, html, `data-provider-capability="search"`)
	assert.Contains(t, html, `data-provider-capability="reader"`)
	assert.Contains(t, html, `src="/app.js" type="module"`)
	assert.NotContains(t, html, `<option value="bing">`)
}

func TestGUIStartsWithWorkbenchAndLinksToOtherViews(t *testing.T) {
	data, err := fs.ReadFile(embeddedAssets, "assets/index.html")
	require.NoError(t, err)
	html := string(data)
	assert.Contains(t, html, `href="#workbench" data-view-link="workbench" aria-current="page"`)
	assert.Contains(t, html, `data-console-view="workbench" aria-labelledby="workbench-title">`)
	for _, view := range []string{"settings", "status"} {
		assert.Contains(t, html, fmt.Sprintf(`href="#%s" data-view-link="%s"`, view, view))
		assert.Contains(t, html, fmt.Sprintf(`data-console-view="%s" aria-labelledby="%s-title" hidden>`, view, view))
	}
	assert.NotContains(t, html, "cdn.jsdelivr.net") // 指标图表不能阻塞工作台初始化。
}

func TestProviderAndEnvAPIsWriteConfigWithoutLeakingValue(t *testing.T) {
	dir := isolatedHome(t)
	server := NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")})

	body := requestJSON(t, server, http.MethodPost, "/api/setup/provider", map[string]any{
		"provider":           "bigmodel",
		"auth_env":           "ZHIPU_APIKEY",
		"enable_search_auto": true,
		"enable_reader_auto": true,
	})
	assert.Contains(t, body, `"provider":"bigmodel"`)

	cfgData, err := os.ReadFile(config.UserConfigPath())
	require.NoError(t, err)
	assert.Contains(t, string(cfgData), `"auth_env": "ZHIPU_APIKEY"`)
	assert.NotContains(t, string(cfgData), "fake-token")

	body = requestJSON(t, server, http.MethodPost, "/api/env", map[string]any{
		"key":   "ZHIPU_APIKEY",
		"value": "fake-token",
	})
	assert.Contains(t, body, `"key":"ZHIPU_APIKEY"`)
	assert.NotContains(t, body, "fake-token")

	info, err := os.Stat(config.EnvFilePath())
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
	values, err := config.ParseEnvFile(config.EnvFilePath())
	require.NoError(t, err)
	assert.Equal(t, "fake-token", values["ZHIPU_APIKEY"])

	rr := request(t, server, http.MethodPost, "/api/env", map[string]any{
		"key":   "ZHIPU_APIKEY",
		"value": "new-token",
	})
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.NotContains(t, rr.Body.String(), "new-token")
}

func TestReaderTestAPIWithLocalServer(t *testing.T) {
	dir := isolatedHome(t)
	longContent := strings.Repeat("full-content-marker ", 320)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Local Page</title></head><body><article><h1>Local Page</h1><p>This is enough content for a local reader smoke test with useful words.</p><p>` + longContent + `</p></article></body></html>`))
	}))
	defer page.Close()

	body := requestJSON(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodPost, "/api/test/reader", map[string]any{
		"url":      page.URL,
		"provider": "builtin-reader",
	})

	assert.Contains(t, body, `"ok":true`)
	assert.Contains(t, body, "Local Page")
	assert.Greater(t, strings.Count(body, "full-content-marker"), 250)
	assert.NotContains(t, body, "truncated")
}

func TestReaderTestAPIDeepSeekFetch(t *testing.T) {
	dir := isolatedHome(t)
	t.Setenv("WEB_TOOLS_NO_METRICS", "1")
	const target = "https://example.com/gui-fixture"
	const token = "offline-newapi-gui-token"
	const markdown = "# GUI Fetch\n\nThe reader keeps [Markdown](https://example.com/)."
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/tools/fetch", r.URL.Path)
		assert.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, map[string]string{"url": target}, body)
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"title": "GUI Fetch", "content": markdown}))
	}))
	defer gateway.Close()
	previousTransport := http.DefaultTransport
	http.DefaultTransport = gateway.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })

	cfg := map[string]any{
		"providers": map[string]config.ProviderConfig{
			"deepseek-newapi": {
				Type:         "deepseek",
				AuthEnv:      "NEWAPI_API_KEY",
				EnabledIfEnv: "NEWAPI_API_KEY",
				Capabilities: []string{"reader"},
				Reader:       &config.ProviderEndpointConfig{URL: gateway.URL + "/v1/tools/fetch"},
			},
		},
		"reader": map[string]any{"min_content_length": 3},
	}
	data, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "web-tools.json"), data, 0600))
	t.Setenv("NEWAPI_API_KEY", token)
	server := NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")})
	payload := map[string]any{"url": target, "provider": "deepseek-newapi"}
	rr := request(t, server, http.MethodPost, "/api/test/reader", payload)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.NotContains(t, rr.Body.String(), token)
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Provider    string            `json:"provider"`
			ExtractMode string            `json:"extract_mode"`
			URL         string            `json:"url"`
			Title       string            `json:"title"`
			Content     string            `json:"content"`
			Metadata    map[string]string `json:"metadata"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &response))
	require.True(t, response.OK)
	assert.Equal(t, "deepseek-newapi", response.Result.Provider)
	assert.Equal(t, "provider:deepseek-newapi", response.Result.ExtractMode)
	assert.Equal(t, target, response.Result.URL)
	assert.Equal(t, "GUI Fetch", response.Result.Title)
	assert.Equal(t, markdown, response.Result.Content)
	assert.Equal(t, "deepseek", response.Result.Metadata["provider_type"])

	t.Setenv("NEWAPI_API_KEY", "")
	rr = request(t, server, http.MethodPost, "/api/test/reader", payload)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "provider auth is not configured")
	assert.NotContains(t, rr.Body.String(), token)
}

func TestTestAPICancelsUpstream(t *testing.T) {
	for _, tc := range []struct {
		name      string
		operation string
		path      string
		provider  string
		timeoutMS int
	}{
		{name: "reader deadline", operation: "reader", path: "/v1/tools/fetch", provider: "auto", timeoutMS: 1000},
		{name: "reader request cancellation", operation: "reader", path: "/v1/tools/fetch", provider: "auto"},
		{name: "builtin reader response body cancellation", operation: "reader", path: "/page", provider: "builtin-reader"},
		{name: "search request cancellation", operation: "search", path: "/v1/tools/search", provider: "deepseek-slow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := isolatedHome(t)
			t.Setenv("WEB_TOOLS_NO_METRICS", "1")
			t.Setenv("NEWAPI_API_KEY", "offline-test-token")
			started := make(chan struct{})
			canceled := make(chan struct{})
			release := make(chan struct{})
			var fallbackCalls atomic.Int32
			upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/fallback" {
					fallbackCalls.Add(1)
					fmt.Fprint(w, `{"title":"Fallback","content":"Should not have called this provider"}`)
					return
				}
				if !assert.Equal(t, tc.path, r.URL.Path) {
					http.NotFound(w, r)
					return
				}
				if r.URL.Path == "/page" {
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, "<html><body><article>")
					w.(http.Flusher).Flush()
				} else {
					var body map[string]any
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				}
				close(started)
				select {
				case <-r.Context().Done():
					close(canceled)
				case <-release:
				}
			}))
			defer upstream.Close()
			previousTransport := http.DefaultTransport
			http.DefaultTransport = upstream.Client().Transport
			t.Cleanup(func() { http.DefaultTransport = previousTransport })

			cfg := map[string]any{
				"providers": map[string]config.ProviderConfig{
					"deepseek-slow": {
						Type: "deepseek", AuthEnv: "NEWAPI_API_KEY", Timeout: 30,
						Capabilities: []string{"reader", "search"},
						Reader:       &config.ProviderEndpointConfig{URL: upstream.URL + "/v1/tools/fetch"},
						Search:       &config.ProviderEndpointConfig{URL: upstream.URL + "/v1/tools/search"},
					},
					"deepseek-fallback": {
						Type: "deepseek", AuthEnv: "NEWAPI_API_KEY", Timeout: 30,
						Capabilities: []string{"reader"},
						Reader:       &config.ProviderEndpointConfig{URL: upstream.URL + "/fallback"},
					},
				},
				"reader": map[string]any{"default_provider_chain": []string{"deepseek-slow", "deepseek-fallback"}},
			}
			data, err := json.Marshal(cfg)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "web-tools.json"), data, 0600))

			server := NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")})
			fields := map[string]any{"provider": tc.provider, "timeout_ms": tc.timeoutMS}
			if tc.operation == "reader" {
				fields["url"] = upstream.URL + "/page"
			} else {
				fields["query"] = "cancel search fixture"
			}
			payload, err := json.Marshal(fields)
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			req := httptest.NewRequest(http.MethodPost, "/api/test/"+tc.operation, bytes.NewReader(payload)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				server.routes().ServeHTTP(rr, req)
			}()
			defer func() {
				cancel()
				close(release)
				waitForGUISignal(t, done, "测试 handler 没有退出")
			}()

			select {
			case <-started:
			case <-done:
				t.Fatalf("测试 handler 在上游收到请求前返回: %d %s", rr.Code, rr.Body.String())
			case <-time.After(5 * time.Second):
				t.Fatal("上游没有收到请求")
			}
			wantMessage := tc.operation + " test timed out"
			if tc.timeoutMS == 0 {
				wantMessage = tc.operation + " test canceled"
				cancel()
			}
			waitForGUISignal(t, canceled, "上游没有收到 context 取消")
			waitForGUISignal(t, done, "测试 handler 没有返回")
			assert.Equal(t, http.StatusBadRequest, rr.Code)
			assert.Contains(t, rr.Body.String(), wantMessage)
			assert.Zero(t, fallbackCalls.Load(), "请求取消后不得触发 fallback")
		})
	}
}

func waitForGUISignal(t *testing.T, signal <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal(message)
	}
}

func TestReaderTestAPIBigModelRequiresAuth(t *testing.T) {
	dir := isolatedHome(t)
	cfg := &config.EditableConfig{}
	config.AddBigModelProvider(cfg, "ZHIPU_APIKEY", false, false)
	require.NoError(t, config.SaveEditableConfig(config.UserConfigPath(), cfg))
	require.NoError(t, os.Unsetenv("ZHIPU_APIKEY"))

	rr := request(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodPost, "/api/test/reader", map[string]any{
		"url":      "https://example.com",
		"provider": "bigmodel",
	})

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "provider auth is not configured")
	assert.Contains(t, rr.Body.String(), "ZHIPU_APIKEY")
}

func TestReaderTestAPIAutoFallsBackToBigModelOnLowQualityBuiltin(t *testing.T) {
	dir := isolatedHome(t)
	t.Setenv("ZHIPU_APIKEY", "test-token")
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Sparse</title></head><body><main><p>tiny</p></main></body></html>`))
	}))
	defer page.Close()
	mcp := newGUIReaderMCPServer(t, `{"title":"Provider Article","url":"https://example.com/provider","content":"Provider body has enough words for GUI fallback","metadata":{"site":"provider"}}`)
	defer mcp.Close()

	cfg := map[string]any{
		"providers": map[string]any{
			"bigmodel": map[string]any{
				"type":         "mcp",
				"auth_env":     "ZHIPU_APIKEY",
				"capabilities": []string{"reader"},
				"reader":       map[string]any{"url": mcp.URL, "tool": "webReader"},
			},
		},
		"reader": map[string]any{
			"browser_fallback":       false,
			"min_content_length":     3,
			"default_provider":       "auto",
			"default_provider_chain": []string{"builtin-reader", "bigmodel"},
		},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	require.NoError(t, err)
	configPath := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(configPath, data, 0644))
	t.Setenv("WEB_TOOLS_CONFIG", configPath)

	body := requestJSON(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodPost, "/api/test/reader", map[string]any{
		"url":      page.URL,
		"provider": "auto",
	})

	assert.Contains(t, body, `"provider":"bigmodel"`)
	assert.Contains(t, body, `"extract_mode":"provider:bigmodel"`)
	assert.Contains(t, body, "Provider Article")

	// 异常回退时仍返回本地拿到的非空正文，并保留降级状态。
	mcp.Close()
	body = requestJSON(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodPost, "/api/test/reader", map[string]any{
		"url": page.URL, "provider": "auto",
	})
	assert.Contains(t, body, `"provider":"builtin-reader"`)
	assert.Contains(t, body, `"fallback_status":"degraded"`)
	assert.Contains(t, body, "tiny")
}

func TestDiagnosticsContainsGuideAndNoSecret(t *testing.T) {
	dir := isolatedHome(t)
	t.Setenv("ZHIPU_APIKEY", "super-secret-token")

	body := requestJSON(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodGet, "/api/diagnostics", nil)

	assert.Contains(t, body, `"repository_url"`)
	assert.Contains(t, body, `"agent_guide"`)
	assert.Contains(t, body, "web-tools upgrade")
	assert.NotContains(t, body, ".tar.gz")
	assert.NotContains(t, body, "web-tools_Darwin")
	assert.NotContains(t, body, "super-secret-token")
}

func TestMetricsAPIsReadResetAndDiagnosticsSummary(t *testing.T) {
	dir := isolatedHome(t)
	metricsFile := filepath.Join(dir, "metrics.json")
	t.Setenv("WEB_TOOLS_METRICS_FILE", metricsFile)
	store := metrics.NewStore("")
	require.NoError(t, store.Record(metrics.Event{
		At:         time.Now(),
		Command:    "web-search",
		Provider:   "duckduckgo",
		Status:     "success",
		DurationMS: 12,
	}))
	server := NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")})

	body := requestJSON(t, server, http.MethodGet, "/api/metrics?range=24h&bucket=auto", nil)
	assert.Contains(t, body, `"ok":true`)
	assert.Contains(t, body, `"web-search"`)
	assert.Contains(t, body, `"search:duckduckgo"`)

	diag := requestJSON(t, server, http.MethodGet, "/api/diagnostics", nil)
	assert.Contains(t, diag, `"metrics"`)
	assert.Contains(t, diag, `"web-search"`)
	assert.NotContains(t, diag, "secret-token")

	reset := requestJSON(t, server, http.MethodPost, "/api/metrics/reset", map[string]any{})
	assert.Contains(t, reset, `"ok":true`)
	after := requestJSON(t, server, http.MethodGet, "/api/metrics", nil)
	assert.NotContains(t, after, `"web-search"`)
}

func TestMetricsAPIRejectsInvalidRange(t *testing.T) {
	dir := isolatedHome(t)
	t.Setenv("WEB_TOOLS_METRICS_FILE", filepath.Join(dir, "metrics.json"))

	rr := request(t, NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")}), http.MethodGet, "/api/metrics?range=3h", nil)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "invalid metrics range")
}

func TestReaderAndSearchTestsRecordSafeMetrics(t *testing.T) {
	dir := isolatedHome(t)
	metricsFile := filepath.Join(dir, "metrics.json")
	t.Setenv("WEB_TOOLS_METRICS_FILE", metricsFile)
	var serverURL string
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"number_of_results":1,"results":[{"title":"GUI Fixture","url":%q,"content":"safe snippet","parsed_url":["http",%q,"/article"]}]}`, serverURL+"/article", strings.TrimPrefix(serverURL, "http://"))
		case "/article":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><title>GUI Fixture</title></head><body><article><p>` + strings.Repeat("private page content marker ", 80) + `</p></article></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fixture.Close()
	serverURL = fixture.URL

	cfg := map[string]any{
		"reader": map[string]any{"cache_dir": filepath.Join(dir, "cache"), "browser_fallback": false, "min_content_length": 20},
		"search": map[string]any{"searxng_url": serverURL, "default_engine": "searxng"},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	require.NoError(t, err)
	configPath := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(configPath, data, 0644))
	t.Setenv("WEB_TOOLS_CONFIG", configPath)

	guiServer := NewServer(Options{Version: "test", SkillDir: filepath.Join(dir, "skills")})
	searchBody := requestJSON(t, guiServer, http.MethodPost, "/api/test/search", map[string]any{
		"query":    "private search query marker",
		"provider": "searxng",
		"limit":    1,
	})
	assert.Contains(t, searchBody, "GUI Fixture")
	readerBody := requestJSON(t, guiServer, http.MethodPost, "/api/test/reader", map[string]any{
		"url":      serverURL + "/article",
		"provider": "builtin-reader",
	})
	assert.Contains(t, readerBody, "GUI Fixture")

	metricsBody := requestJSON(t, guiServer, http.MethodGet, "/api/metrics", nil)
	assert.Contains(t, metricsBody, `"gui-test-search"`)
	assert.Contains(t, metricsBody, `"gui-test-reader"`)
	assert.NotContains(t, metricsBody, "private search query marker")
	assert.NotContains(t, metricsBody, serverURL)
	assert.NotContains(t, metricsBody, "private page content marker")
}

func isolatedHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	origDir, err := os.Getwd()
	require.NoError(t, err)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("WEB_TOOLS_CONFIG", "")
	t.Setenv("WEB_TOOLS_ENV", "")
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() {
		_ = os.Chdir(origDir)
	})
	return dir
}

func requestJSON(t *testing.T, server *Server, method string, path string, payload any) string {
	t.Helper()
	rr := request(t, server, method, path, payload)
	require.True(t, rr.Code >= 200 && rr.Code < 300, rr.Body.String())
	return compactJSON(t, rr.Body.Bytes())
}

func request(t *testing.T, server *Server, method string, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		require.NoError(t, json.NewEncoder(&body).Encode(payload))
	}
	req := httptest.NewRequest(method, "http://localhost"+path, &body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	server.routes().ServeHTTP(rr, req)
	return rr
}

func compactJSON(t *testing.T, data []byte) string {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal(data, &v))
	out, err := json.Marshal(v)
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func newGUIReaderMCPServer(t *testing.T, readerPayload string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream;charset=UTF-8")
		var req map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		switch req["method"] {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "test-session")
			fmt.Fprintf(w, "id:1\nevent:message\ndata:{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2024-11-05\",\"capabilities\":{\"tools\":{\"listChanged\":true}},\"serverInfo\":{\"name\":\"mock\",\"version\":\"0.0.1\"}}}\n\n")
		case "notifications/initialized":
			fmt.Fprintf(w, "id:1\nevent:message\ndata:{\"jsonrpc\":\"2.0\",\"result\":{}}\n\n")
		case "tools/call":
			text, _ := json.Marshal(readerPayload)
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      3,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": string(text)}},
					"isError": false,
				},
			})
			fmt.Fprintf(w, "id:1\nevent:message\ndata:%s\n\n", payload)
		default:
			t.Fatalf("unexpected method %v", req["method"])
		}
	}))
}

func TestServerShutdownWithoutStart(t *testing.T) {
	server := NewServer(Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, server.Shutdown(ctx))
}
