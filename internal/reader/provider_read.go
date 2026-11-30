package reader

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
	mcpprovider "github.com/koda-claw/web-tools/internal/provider/mcp"
)

type ProviderReadResult struct {
	Title    string
	URL      string
	Content  string
	Metadata map[string]string
}

// ReadWithProvider dispatches URL reads for remote providers used by the CLI and GUI.
func ReadWithProvider(ctx context.Context, selected provider.Provider, target string, defaultTimeout int) (*ProviderReadResult, error) {
	cfg := selected.Config
	key := os.Getenv(cfg.AuthEnv)
	switch cfg.Type {
	case "mcp":
		result, err := mcpprovider.NewClient(cfg, key).Read(ctx, target)
		if err != nil {
			return nil, err
		}
		return &ProviderReadResult{Title: result.Title, URL: result.URL, Content: result.Content, Metadata: result.Metadata}, nil
	case "deepseek":
		if cfg.Reader == nil || cfg.Reader.URL == "" {
			return nil, apperrors.NewInputError("DeepSeek Fetch endpoint is missing", "configure the provider's reader.url", nil)
		}
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = defaultTimeout
		}
		if timeout <= 0 {
			timeout = config.DefaultTimeout
		}
		client := &http.Client{
			Timeout: time.Duration(timeout) * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		return fetchDeepSeek(ctx, client, selected.ID, cfg.Reader.URL, cfg.AuthEnv, key, target)
	default:
		return nil, apperrors.NewInputError("unsupported reader provider type", fmt.Sprintf("provider %q uses type %q", selected.ID, cfg.Type), []string{"use builtin-reader or a provider with type mcp or deepseek"})
	}
}

const deepSeekMaxFetchResponseBytes = 8 << 20

func fetchDeepSeek(ctx context.Context, client *http.Client, providerID, endpoint, authEnv, key, target string) (*ProviderReadResult, error) {
	pageURL, err := url.Parse(target)
	if err != nil || len(target) > 8192 || (pageURL.Scheme != "http" && pageURL.Scheme != "https") || pageURL.Hostname() == "" || pageURL.User != nil {
		return nil, apperrors.NewInputError("invalid DeepSeek Fetch URL", "provide an HTTP(S) URL with a host, no user credentials, and at most 8192 bytes", nil)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, apperrors.NewInputError("DeepSeek Fetch API key is missing", "a non-empty API key is required", []string{"configure " + authEnv})
	}
	pageURL.Fragment = ""
	pageURL.RawFragment = ""
	payload, err := json.Marshal(struct {
		URL string `json:"url"`
	}{URL: pageURL.String()})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil || req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return nil, apperrors.NewInputError("invalid DeepSeek Fetch endpoint", "the configured URL must be HTTPS without user credentials", nil)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, deepSeekFetchNetworkError(providerID, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, deepSeekFetchStatusError(providerID, authEnv, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, deepSeekMaxFetchResponseBytes+1))
	if err != nil {
		return nil, deepSeekFetchNetworkError(providerID, err)
	}
	var decoded struct {
		Title   string  `json:"title"`
		Content *string `json:"content"`
	}
	fields := map[string]string{"provider": providerID}
	if len(body) > deepSeekMaxFetchResponseBytes || json.Unmarshal(body, &decoded) != nil || decoded.Content == nil {
		return nil, apperrors.NewEngineError("invalid DeepSeek Fetch API response", "expected a bounded JSON response with a content string", fields, nil)
	}
	if strings.TrimSpace(*decoded.Content) == "" {
		return nil, apperrors.NewExtractError("DeepSeek Fetch returned empty content", "the response did not contain usable Markdown", fields, nil, []string{"try --provider builtin-reader"})
	}
	return &ProviderReadResult{Title: decoded.Title, URL: pageURL.String(), Content: *decoded.Content}, nil
}

func deepSeekFetchNetworkError(providerID string, err error) error {
	detail := "request failed"
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		detail = "request timed out"
	}
	return apperrors.NewNetworkError("DeepSeek Fetch API request failed", detail, map[string]string{"provider": providerID}, []string{"check network connectivity and the provider timeout"})
}

func deepSeekFetchStatusError(providerID, authEnv string, status int) error {
	suggestion := "check the DeepSeek Fetch API documentation"
	switch status {
	case http.StatusUnauthorized:
		suggestion = "check the API key configured in " + authEnv
	case http.StatusPaymentRequired:
		suggestion = "check the balance of the provider account"
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound:
		suggestion = "check that the URL is public and can be read, and that the token permits this endpoint"
	case http.StatusTooManyRequests, http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		suggestion = "wait before retrying; for a gateway check the deepseek-fetch channel and group"
	}
	return apperrors.NewEngineError("DeepSeek Fetch API returned an error", fmt.Sprintf("HTTP %d", status), map[string]string{"provider": providerID, "status_code": fmt.Sprint(status)}, []string{suggestion})
}
