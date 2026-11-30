package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
)

const deepSeekMaxResponseBytes = 4 << 20

type deepSeekSearchEngine struct {
	id       string
	endpoint string
	apiKey   string
	authEnv  string
	client   *http.Client
}

type deepSeekSearchRequest struct {
	Query string `json:"query"`
	Count int    `json:"count"`
}

type deepSeekSearchResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Snippet string `json:"snippet"`
		Summary string `json:"summary"`
		Date    string `json:"date"`
	} `json:"results"`
}

func newDeepSeekSearchEngine(id string, cfg config.ProviderConfig, apiKey string) *deepSeekSearchEngine {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = config.DefaultTimeout
	}
	return &deepSeekSearchEngine{
		id:       id,
		endpoint: cfg.Search.URL,
		apiKey:   strings.TrimSpace(apiKey),
		authEnv:  cfg.AuthEnv,
		client: &http.Client{
			Timeout: time.Duration(timeout) * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (e *deepSeekSearchEngine) Name() string { return e.id }

func (e *deepSeekSearchEngine) HealthCheck() error {
	if e.apiKey == "" {
		return apperrors.NewInputError("DeepSeek Search API key is missing", "a non-empty API key is required", []string{"configure " + e.authEnv})
	}
	return nil
}

func (e *deepSeekSearchEngine) Query(query string, opts SearchOptions) ([]RawResult, error) {
	return e.QueryContext(context.Background(), query, opts)
}

func (e *deepSeekSearchEngine) QueryContext(ctx context.Context, query string, opts SearchOptions) ([]RawResult, error) {
	query, err := deepSeekQuery(query, opts, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if opts.Limit < 1 || opts.Limit > 50 {
		return nil, apperrors.NewInputError("invalid DeepSeek search limit", "--limit must be between 1 and 50", nil)
	}

	payload, err := json.Marshal(deepSeekSearchRequest{Query: query, Count: opts.Limit})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(payload))
	if err != nil || req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return nil, apperrors.NewInputError("invalid DeepSeek search endpoint", "the configured URL must be HTTPS without user credentials", nil)
	}
	req.Header.Set("Authorization", "Bearer "+e.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, e.networkError("request failed", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, e.statusError(resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, deepSeekMaxResponseBytes+1))
	if err != nil {
		return nil, e.networkError("failed to read response", err)
	}
	var decoded deepSeekSearchResponse
	if len(body) > deepSeekMaxResponseBytes || json.Unmarshal(body, &decoded) != nil || decoded.Results == nil {
		return nil, apperrors.NewEngineError("invalid DeepSeek Search API response", "expected a bounded JSON response with a results array", map[string]string{"provider": e.id}, nil)
	}

	results := make([]RawResult, 0, len(decoded.Results))
	for _, result := range decoded.Results {
		link := strings.TrimSpace(result.URL)
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			continue
		}
		snippet := result.Snippet
		if strings.TrimSpace(snippet) == "" {
			snippet = result.Summary
		}
		raw := RawResult{Title: result.Title, URL: link, Snippet: snippet}
		if result.Date != "" {
			raw.Extra = map[string]string{"published_date": result.Date}
		}
		results = append(results, raw)
		if len(results) == opts.Limit {
			break
		}
	}
	if len(decoded.Results) > 0 && len(results) == 0 {
		return nil, apperrors.NewEngineError("invalid DeepSeek Search API response", "no results contain usable HTTP(S) URLs", map[string]string{"provider": e.id}, nil)
	}
	return results, nil
}

func deepSeekQuery(query string, opts SearchOptions, now time.Time) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", apperrors.NewInputError("invalid DeepSeek search query", "query cannot be blank", nil)
	}
	if opts.Category != "" && opts.Category != "general" {
		return "", apperrors.NewInputError("unsupported DeepSeek search category", "only general web search is available", []string{"use --category general or select another provider"})
	}
	switch opts.Locale {
	case "", "auto":
	case "zh-CN":
		query += " lang:zh"
	case "en-US":
		query += " lang:en"
	default:
		return "", apperrors.NewInputError("unsupported DeepSeek locale", "use auto, zh-CN or en-US", nil)
	}
	var since time.Time
	switch opts.TimeRange {
	case "", "any":
	case "day":
		since = now.AddDate(0, 0, -1)
	case "week":
		since = now.AddDate(0, 0, -7)
	case "month":
		since = now.AddDate(0, 0, -30)
	case "year":
		since = now.AddDate(-1, 0, 0)
	default:
		return "", apperrors.NewInputError("unsupported DeepSeek time range", "use any, day, week, month or year", nil)
	}
	if !since.IsZero() {
		query += " after:" + since.Format(time.DateOnly)
	}
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > 128 {
		return "", apperrors.NewInputError("invalid DeepSeek search query", "query must be valid UTF-8 with at most 128 characters, including search operators", []string{"shorten the query or remove filters"})
	}
	return query, nil
}

func (e *deepSeekSearchEngine) networkError(detail string, err error) error {
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		detail += ": timed out"
	}
	return apperrors.NewNetworkError("DeepSeek Search API request failed", detail, map[string]string{"provider": e.id}, []string{"check network connectivity or the provider timeout"})
}

func (e *deepSeekSearchEngine) statusError(status int) error {
	suggestion := "check the DeepSeek Search API documentation"
	switch status {
	case http.StatusBadRequest:
		suggestion = "check the query and limit"
	case http.StatusUnauthorized:
		suggestion = "check the API key configured in " + e.authEnv
	case http.StatusPaymentRequired:
		suggestion = "check the balance of the DeepSeek account"
	case http.StatusTooManyRequests, http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		suggestion = "wait before retrying or use another search provider"
	}
	detail := fmt.Sprintf("HTTP %d", status)
	err := apperrors.NewEngineError("DeepSeek Search API returned an error", detail, map[string]string{"provider": e.id, "status_code": fmt.Sprint(status)}, []string{suggestion})
	if status == http.StatusTooManyRequests {
		return &RateLimitError{Engine: e.id, Reason: detail, Err: err}
	}
	return err
}
