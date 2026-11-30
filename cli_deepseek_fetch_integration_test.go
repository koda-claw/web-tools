package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const cliFetchTestCA = "WEB_TOOLS_TEST_FETCH_CA"

func TestCLIIntegrationDeepSeekNewAPIConfigCompatibility(t *testing.T) {
	const target = "https://example.com/article?lang=zh"
	const token = "offline-newapi-cli-token"
	const query = "New API fixture"
	const title = "Fetch fixture"
	const markdown = "# Fixture\n\nA [link](https://example.com/) in the fetched page."
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tools/search":
			assert.Equal(t, map[string]any{"query": query, "count": float64(1)}, body)
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{{"title": title, "url": target}}}))
		case "/v1/tools/fetch":
			assert.Equal(t, map[string]any{"url": target}, body)
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"title": title, "content": markdown}))
		default:
			t.Errorf("unexpected gateway path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer gateway.Close()

	dir := t.TempDir()
	caPath := filepath.Join(dir, "fixture-ca.pem")
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: gateway.Certificate().Raw})
	require.NoError(t, os.WriteFile(caPath, ca, 0600))
	profile := config.ProviderConfig{
		Type:         "deepseek",
		AuthEnv:      "NEWAPI_API_KEY",
		EnabledIfEnv: "NEWAPI_API_KEY",
		Capabilities: []string{"search"},
		Search:       &config.ProviderEndpointConfig{URL: gateway.URL + "/v1/tools/search"},
	}
	writeProfile := func(profile config.ProviderConfig) {
		t.Helper()
		data, err := json.Marshal(map[string]any{
			"providers": map[string]config.ProviderConfig{"deepseek-newapi": profile},
			"reader":    map[string]any{"min_content_length": 3, "cache_dir": filepath.Join(dir, "cache")},
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "web-tools.json"), data, 0600))
	}
	writeProfile(profile)
	envPath := filepath.Join(dir, "fixture.env")
	require.NoError(t, os.WriteFile(envPath, []byte("NEWAPI_API_KEY="+token+"\n"), 0600))

	bin, err := os.Executable()
	require.NoError(t, err)
	run := func(action, input string, flags ...string) ([]byte, string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		args := []string{"-test.run=^TestDeepSeekFetchCLIProcess$", "--", action, input, "--provider", "deepseek-newapi", "--json"}
		cmd := exec.CommandContext(ctx, bin, append(args, flags...)...)
		cmd.Dir = dir
		for _, entry := range isolatedCLIEnv(t) {
			name, _, _ := strings.Cut(entry, "=")
			if !strings.EqualFold(name, "NEWAPI_API_KEY") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, cliFetchTestCA+"="+caPath, "WEB_TOOLS_ENV="+envPath, "WEB_TOOLS_NO_METRICS=1")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		return stdout, stderr.String(), err
	}
	checkSearch := func() {
		t.Helper()
		stdout, stderr, err := run("web-search", query, "--limit", "1", "--locale", "auto")
		require.NoError(t, err, "stderr: %s", stderr)
		assert.Empty(t, stderr)
		assert.NotContains(t, string(stdout), token)
		var search struct {
			OK     bool `json:"ok"`
			Result struct {
				Provider string `json:"provider"`
				Results  []struct {
					URL string `json:"url"`
				} `json:"results"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(stdout, &search))
		require.True(t, search.OK)
		assert.Equal(t, "deepseek-newapi", search.Result.Provider)
		require.Len(t, search.Result.Results, 1)
		assert.Equal(t, target, search.Result.Results[0].URL)
	}
	checkSearch()
	_, stderr, err := run("web-reader", target)
	require.Error(t, err)
	assert.Contains(t, stderr, "provider capability mismatch")
	assert.NotContains(t, stderr, token)

	profile.Capabilities = []string{"search", "reader"}
	profile.Reader = &config.ProviderEndpointConfig{URL: gateway.URL + "/v1/tools/fetch"}
	writeProfile(profile)
	checkSearch()
	stdout, stderr, err := run("web-reader", target)
	require.NoError(t, err, "stderr: %s", stderr)
	assert.Empty(t, stderr)
	assert.NotContains(t, string(stdout), token)

	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			URL         string            `json:"url"`
			Title       string            `json:"title"`
			Content     string            `json:"content"`
			Format      string            `json:"format"`
			ExtractMode string            `json:"extract_mode"`
			Metadata    map[string]string `json:"metadata"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(stdout, &response))
	require.True(t, response.OK)
	assert.Equal(t, target, response.Result.URL)
	assert.Equal(t, title, response.Result.Title)
	assert.Equal(t, markdown, response.Result.Content)
	assert.Equal(t, "markdown", response.Result.Format)
	assert.Equal(t, "provider:deepseek-newapi", response.Result.ExtractMode)
	assert.Equal(t, "deepseek-newapi", response.Result.Metadata["provider"])
	assert.Equal(t, "deepseek", response.Result.Metadata["provider_type"])
}

// 只在子进程中信任测试证书，再执行正常 CLI 入口。
func TestDeepSeekFetchCLIProcess(t *testing.T) {
	caPath := os.Getenv(cliFetchTestCA)
	if caPath == "" {
		t.Skip("CLI subprocess only")
	}
	separator := slices.Index(os.Args, "--")
	require.GreaterOrEqual(t, separator, 0)
	ca, err := os.ReadFile(caPath)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(ca))
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	os.Args = append([]string{os.Args[0]}, os.Args[separator+1:]...)
	main()
	os.Exit(0)
}
