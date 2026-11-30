package webreader

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/koda-claw/web-tools/internal/reader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type readerTestTransport func(*http.Request) (*http.Response, error)

func (f readerTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReaderCommandTimeoutUsesConfigUnlessExplicit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("WEB_TOOLS_CONFIG", "")
	t.Setenv("WEB_TOOLS_ENV", "")
	t.Setenv("WEB_READER_TIMEOUT", "42")
	t.Setenv("WEB_TOOLS_NO_METRICS", "1")
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>Page</title></head><body><article><p>This fixture contains a small body.</p></article></body></html>`)
	}))
	defer page.Close()
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, tc := range []struct {
		name string
		flag []string
		want time.Duration
	}{
		{"configured", nil, 42 * time.Second},
		{"explicit", []string{"--timeout", "9"}, 9 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var observed time.Duration
			http.DefaultTransport = readerTestTransport(func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, page.URL, r.URL.String())
				deadline, ok := r.Context().Deadline()
				assert.True(t, ok)
				observed = time.Until(deadline)
				return old.RoundTrip(r)
			})
			cmd := Cmd()
			cmd.SetArgs(append([]string{page.URL, "--provider", "builtin-reader", "--no-cache", "--output", filepath.Join(t.TempDir(), "page.md")}, tc.flag...))
			require.NoError(t, cmd.Execute())
			assert.Greater(t, observed, tc.want-time.Second)
			assert.LessOrEqual(t, observed, tc.want)
		})
	}
}

func TestReaderChainPreservesBodyOnRemoteFailure(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Reader.MinContentLength = 10
	cfg.Reader.BrowserFallback = false
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>Local</title></head><body><article><p>usable fragment</p></article></body></html>`)
	}))
	defer page.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer remote.Close()
	input, err := reader.ParseInput(page.URL)
	require.NoError(t, err)
	selection := readerProviderSelection{auto: true, providers: []provider.Provider{
		{ID: "builtin-reader", Config: cfg.Providers["builtin-reader"]},
		{ID: "backup", Config: config.ProviderConfig{Type: "mcp", Reader: &config.ProviderEndpointConfig{URL: remote.URL, Tool: "webReader"}}},
	}}
	result, err := handleURLInputWithProviders(context.Background(), input, cfg, selection, "", nil, true, false, "", extractMain, formatMarkdown)
	require.NoError(t, err)
	assert.Contains(t, result.Content, "usable fragment")
	assert.Equal(t, "degraded", result.Metadata["fallback_status"])

	selection.auto = false
	selection.providers = selection.providers[1:]
	_, err = handleURLInputWithProviders(context.Background(), input, cfg, selection, "", nil, true, false, "", extractMain, formatMarkdown)
	require.Error(t, err)
}
