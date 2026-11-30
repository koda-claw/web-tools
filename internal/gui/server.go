package gui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/metrics"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/koda-claw/web-tools/internal/reader"
	"github.com/koda-claw/web-tools/internal/search"
	"github.com/koda-claw/web-tools/internal/setupcheck"
)

//go:embed assets/*
var embeddedAssets embed.FS

// Options configures the local GUI server.
type Options struct {
	Version  string
	Host     string
	Port     int
	NoOpen   bool
	SkillDir string
}

// Server is the local GUI HTTP server.
type Server struct {
	opts       Options
	httpServer *http.Server
	listener   net.Listener
	settingsMu sync.Mutex
}

// NewServer creates a GUI server with safe local defaults.
func NewServer(opts Options) *Server {
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.SkillDir == "" {
		opts.SkillDir = "~/.codex/skills"
	}
	return &Server{opts: opts}
}

// Start binds and starts the HTTP server.
func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%d", s.opts.Host, s.opts.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.listener = listener
	s.httpServer = &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := s.httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "web-tools gui server error: %v\n", err)
		}
	}()
	return nil
}

// Shutdown stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

// URL returns the local server URL.
func (s *Server) URL() string {
	if s.listener == nil {
		return ""
	}
	return "http://" + s.listener.Addr().String()
}

// OpenBrowser opens the GUI URL in the platform default browser.
func (s *Server) OpenBrowser() error {
	if s.opts.NoOpen {
		return nil
	}
	url := s.URL()
	if url == "" {
		return nil
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/providers", s.handleProviders)
	mux.HandleFunc("POST /api/setup/provider", s.settingsWrite(s.handleSetupProvider))
	mux.HandleFunc("POST /api/setup/gateway", s.settingsWrite(s.handleSetupGateway))
	mux.HandleFunc("POST /api/env", s.settingsWrite(s.handleEnv))
	mux.HandleFunc("POST /api/test/search", s.handleTestSearch)
	mux.HandleFunc("POST /api/test/reader", s.handleTestReader)
	mux.HandleFunc("GET /api/metrics", s.handleMetrics)
	mux.HandleFunc("POST /api/metrics/reset", s.handleMetricsReset)
	mux.HandleFunc("GET /api/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("GET /api/agent-guide", s.handleAgentGuide)

	assets, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return secureHeaders(mux)
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type StatusResponse struct {
	OK            bool              `json:"ok"`
	Version       string            `json:"version"`
	Setup         setupcheck.Report `json:"setup"`
	RepositoryURL string            `json:"repository_url"`
	GeneratedAt   time.Time         `json:"generated_at"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	report := setupcheck.Run(setupcheck.Options{
		Version:  s.opts.Version,
		SkillDir: s.opts.SkillDir,
		Provider: "bigmodel",
		AuthEnv:  "ZHIPU_APIKEY",
	})
	writeJSON(w, http.StatusOK, StatusResponse{
		OK:            report.OK,
		Version:       s.opts.Version,
		Setup:         report,
		RepositoryURL: repositoryURL,
		GeneratedAt:   time.Now(),
	})
}

type providerSetupRequest struct {
	Provider         string `json:"provider"`
	AuthEnv          string `json:"auth_env"`
	EnableSearchAuto bool   `json:"enable_search_auto"`
	EnableReaderAuto bool   `json:"enable_reader_auto"`
}

func (s *Server) handleSetupProvider(w http.ResponseWriter, r *http.Request) {
	var req providerSetupRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Provider == "" {
		req.Provider = "bigmodel"
	}
	if req.AuthEnv == "" {
		req.AuthEnv = "ZHIPU_APIKEY"
	}
	if req.Provider != "bigmodel" {
		writeError(w, apperrors.NewInputError("unsupported provider", "GUI currently supports BigModel setup", []string{"use provider=bigmodel"}))
		return
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	path := config.UserConfigPath()
	editable, err := config.LoadEditableConfig(path)
	if err != nil {
		writeError(w, apperrors.NewInputError("cannot load config", err.Error(), []string{"check config file JSON"}))
		return
	}
	config.AddBigModelProvider(editable, req.AuthEnv, req.EnableSearchAuto, req.EnableReaderAuto)
	if err := config.SaveEditableConfig(path, editable); err != nil {
		writeError(w, apperrors.NewInputError("cannot write config", err.Error(), []string{"check config directory permissions"}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"config_path": path,
		"provider":    req.Provider,
		"auth_env":    req.AuthEnv,
		"status":      setupcheck.Run(setupcheck.Options{Version: s.opts.Version, SkillDir: s.opts.SkillDir}),
	})
}

type envRequest struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	EnvFile string `json:"env_file"`
	Force   bool   `json:"force"`
}

func (s *Server) handleEnv(w http.ResponseWriter, r *http.Request) {
	var req envRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Key == "" {
		req.Key = "ZHIPU_APIKEY"
	}
	req.Value = strings.TrimSpace(req.Value)
	if req.Value == "" || strings.ContainsAny(req.Value, "\r\n\x00") {
		writeError(w, apperrors.NewInputError("invalid env value", "enter a non-empty single-line API key", nil))
		return
	}
	if req.EnvFile == "" {
		req.EnvFile = config.EnvFilePath()
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	oldValue, wasLoaded := os.LookupEnv(req.Key)
	if err := config.WriteEnvValue(req.EnvFile, req.Key, req.Value, req.Force); err != nil {
		writeError(w, apperrors.NewInputError("cannot write env file", err.Error(), []string{"enable overwrite if replacing an existing key"}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"env_file":         config.ExpandHome(req.EnvFile),
		"key":              req.Key,
		"restart_required": wasLoaded && oldValue != req.Value,
		"status":           setupcheck.Run(setupcheck.Options{Version: s.opts.Version, SkillDir: s.opts.SkillDir}),
	})
}

type searchTestRequest struct {
	Query     string `json:"query"`
	Provider  string `json:"provider"`
	Limit     int    `json:"limit"`
	TimeoutMS int    `json:"timeout_ms"`
}

func (s *Server) handleTestSearch(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var metric metrics.Event
	var recordErr error
	defer func() {
		metrics.ObserveCommand(start, "gui-test-search", metric, recordErr)
	}()

	var req searchTestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		recordErr = apperrors.NewInputError("missing query", "query cannot be empty", []string{"enter a search query"})
		writeError(w, recordErr)
		return
	}
	if req.Limit <= 0 || req.Limit > 10 {
		req.Limit = 3
	}
	cfg, err := config.Load()
	if err != nil {
		recordErr = apperrors.NewInputError("cannot load configuration", err.Error(), []string{"check config file format"})
		writeError(w, recordErr)
		return
	}
	opts := search.SearchOptions{Limit: req.Limit}
	if req.Provider != "" {
		opts.Provider = req.Provider
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeoutFromMS(req.TimeoutMS, 20*time.Second))
	defer cancel()
	type result struct {
		resp *search.SearchResponse
		err  error
	}
	// 旧引擎可能不响应取消，handler 仍需要按时返回。
	ch := make(chan result, 1)
	go func() {
		resp, err := search.NewSearchWithConfig(*cfg).DoContext(ctx, req.Query, opts)
		ch <- result{resp: resp, err: err}
	}()
	select {
	case <-ctx.Done():
		recordErr = guiTestContextError("search", ctx.Err())
		writeError(w, recordErr)
	case res := <-ch:
		if err := ctx.Err(); err != nil {
			recordErr = guiTestContextError("search", err)
			writeError(w, recordErr)
			return
		}
		if res.err != nil {
			recordErr = res.err
			writeError(w, recordErr)
			return
		}
		metric.Provider = firstNonEmpty(res.resp.Provider, res.resp.Engine, opts.Provider, opts.Engine)
		metric.ResultCount = res.resp.Total
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res.resp})
	}
}

type readerTestRequest struct {
	URL       string `json:"url"`
	Provider  string `json:"provider"`
	TimeoutMS int    `json:"timeout_ms"`
}

func (s *Server) handleTestReader(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var metric metrics.Event
	var recordErr error
	defer func() {
		metrics.ObserveCommand(start, "gui-test-reader", metric, recordErr)
	}()

	var req readerTestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.URL) == "" {
		recordErr = apperrors.NewInputError("missing url", "url cannot be empty", []string{"enter an http:// or https:// URL"})
		writeError(w, recordErr)
		return
	}
	input, err := reader.ParseInput(req.URL)
	if err != nil || input == nil || input.Type != reader.InputURL {
		recordErr = apperrors.NewInputError("invalid reader URL", "reader test only accepts http:// or https:// URLs", []string{"use a web URL"})
		writeError(w, recordErr)
		return
	}
	cfg, err := config.Load()
	if err != nil {
		recordErr = apperrors.NewInputError("cannot load configuration", err.Error(), []string{"check config file format"})
		writeError(w, recordErr)
		return
	}
	defaultTimeout := cfg.Reader.DefaultTimeout
	if defaultTimeout <= 0 {
		defaultTimeout = config.DefaultTimeout
	}
	timeout := timeoutFromMS(req.TimeoutMS, time.Duration(defaultTimeout)*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	// 向上取整以免后端的整秒超时早于 GUI 的毫秒级预算。
	cfg.Reader.DefaultTimeout = int((timeout + time.Second - 1) / time.Second)
	providerID := req.Provider
	if providerID == "" {
		providerID = "auto"
	}
	selection, err := selectGUIReaderProviders(*cfg, providerID)
	if err != nil {
		recordErr = err
		writeError(w, recordErr)
		return
	}
	body, err := s.runGUIReaderProviders(ctx, input, *cfg, selection, &metric)
	if ctxErr := ctx.Err(); ctxErr != nil {
		recordErr = guiTestContextError("reader", ctxErr)
		writeError(w, recordErr)
		return
	}
	if err != nil {
		recordErr = err
		writeError(w, recordErr)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func guiTestContextError(operation string, err error) error {
	if err == context.DeadlineExceeded {
		return apperrors.NewNetworkError(operation+" test timed out", err.Error(), nil, []string{"increase the timeout or try another provider"})
	}
	return apperrors.NewNetworkError(operation+" test canceled", err.Error(), nil, nil)
}

func selectGUIReaderProvider(cfg config.Config, requested string) (provider.Provider, error) {
	selection, err := selectGUIReaderProviders(cfg, requested)
	if err != nil {
		return provider.Provider{}, err
	}
	return selection.providers[0], nil
}

type guiReaderProviderSelection struct {
	providers []provider.Provider
	auto      bool
}

func selectGUIReaderProviders(cfg config.Config, requested string) (guiReaderProviderSelection, error) {
	reg, err := provider.NewRegistry(cfg.Providers)
	if err != nil {
		return guiReaderProviderSelection{}, err
	}
	switch requested {
	case "", "auto":
		chain := cfg.Reader.DefaultProviderChain
		if len(chain) == 0 {
			chain = []string{"builtin-reader"}
		}
		providers, _, err := reg.ResolveChain(chain, provider.CapabilityReader)
		if err != nil {
			return guiReaderProviderSelection{}, err
		}
		if len(providers) == 0 {
			return guiReaderProviderSelection{}, apperrors.NewInputError(
				"no reader providers available",
				"reader auto chain did not resolve to any enabled reader providers",
				[]string{"check reader.default_provider_chain", "configure provider auth envs"},
			)
		}
		return guiReaderProviderSelection{providers: providers, auto: true}, nil
	default:
		selected, err := reg.Get(requested, provider.CapabilityReader)
		if err != nil {
			return guiReaderProviderSelection{}, err
		}
		if selected.ID != "builtin-reader" && selected.Config.Type != "mcp" && selected.Config.Type != "deepseek" {
			return guiReaderProviderSelection{}, apperrors.NewInputError(
				"reader provider is not implemented in GUI",
				fmt.Sprintf("provider %q uses unsupported type %q", requested, selected.Config.Type),
				[]string{"use builtin-reader or a provider with type mcp or deepseek"},
			)
		}
		return guiReaderProviderSelection{providers: []provider.Provider{selected}}, nil
	}
}

func (s *Server) runGUIReaderProviders(ctx context.Context, input *reader.Input, cfg config.Config, selection guiReaderProviderSelection, metric *metrics.Event) (map[string]any, error) {
	body, degraded, err := reader.RunProviderChain(ctx, selection.providers, selection.auto,
		func(ctx context.Context, selected provider.Provider) (map[string]any, error) {
			return s.runGUIReaderProvider(ctx, input, cfg, selected)
		},
		func(body map[string]any) reader.ProviderReadQuality {
			result, _ := body["result"].(map[string]any)
			quality, _ := result["quality"].(guiQualityInfo)
			content, _ := result["content"].(string)
			return reader.ProviderReadQuality{Usable: strings.TrimSpace(content) != "", NeedsFallback: quality.NeedsFallback, WordCount: quality.WordCount}
		}, nil)
	if err != nil {
		return nil, err
	}
	result, _ := body["result"].(map[string]any)
	if degraded {
		metadata, _ := result["metadata"].(map[string]string)
		if metadata == nil {
			metadata = make(map[string]string)
			result["metadata"] = metadata
		}
		metadata["fallback_status"] = "degraded"
	}
	applyGUIReaderMetric(metric, result)
	return body, nil
}

func (s *Server) runGUIReaderProvider(ctx context.Context, input *reader.Input, cfg config.Config, selected provider.Provider) (map[string]any, error) {
	if selected.ID == "builtin-reader" {
		return s.runBuiltinReaderTest(ctx, input, cfg, selected)
	}
	return s.runProviderReaderTest(ctx, input, cfg, selected)
}

func (s *Server) runBuiltinReaderTest(ctx context.Context, input *reader.Input, cfg config.Config, selected provider.Provider) (map[string]any, error) {
	fetcher := reader.NewFetcher(cfg.Reader)
	fetchResult, err := fetcher.FetchContext(ctx, input.URL.String())
	if err != nil {
		return nil, err
	}
	defer fetchResult.Body.Close()
	extracted, err := reader.NewExtractor(cfg.Reader).Extract(fetchResult.Body, input.URL)
	if err != nil {
		return nil, err
	}
	wordCount := len(strings.Fields(extracted.TextContent))
	quality := guiQuality(wordCount, cfg.Reader.MinContentLength)
	return map[string]any{
		"ok": true,
		"result": map[string]any{
			"source":       input.URL.String(),
			"url":          fetchResult.URL,
			"title":        extracted.Title,
			"content":      extracted.Content,
			"text_content": extracted.TextContent,
			"word_count":   wordCount,
			"content_type": reader.GuessContentType(input.URL.String(), extracted.SiteName, extracted.Metadata),
			"extract_mode": "readability",
			"fetched_at":   time.Now(),
			"provider":     selected.ID,
			"quality":      quality,
		},
	}, nil
}

func (s *Server) runProviderReaderTest(ctx context.Context, input *reader.Input, cfg config.Config, selected provider.Provider) (map[string]any, error) {
	result, err := reader.ReadWithProvider(ctx, selected, input.URL.String(), cfg.Reader.DefaultTimeout)
	if err != nil {
		return nil, err
	}
	content := result.Content
	wordCount := len(strings.Fields(content))
	quality := guiQuality(wordCount, cfg.Reader.MinContentLength)
	metadata := result.Metadata
	if metadata == nil {
		metadata = map[string]string{}
	}
	metadata["provider"] = selected.ID
	metadata["provider_type"] = selected.Config.Type
	title := result.Title
	if title == "" {
		title = input.URL.String()
	}
	return map[string]any{
		"ok": true,
		"result": map[string]any{
			"source":       input.URL.String(),
			"url":          result.URL,
			"title":        title,
			"content":      content,
			"text_content": content,
			"word_count":   wordCount,
			"content_type": reader.GuessContentType(input.URL.String(), "", metadata),
			"extract_mode": "provider:" + selected.ID,
			"fetched_at":   time.Now(),
			"provider":     selected.ID,
			"metadata":     metadata,
			"quality":      quality,
		},
	}, nil
}

func applyGUIReaderMetric(metric *metrics.Event, result map[string]any) {
	if metric == nil || result == nil {
		return
	}
	if providerID, ok := result["provider"].(string); ok {
		metric.Provider = providerID
	}
	if wordCount, ok := result["word_count"].(int); ok {
		metric.WordCountBucket = metrics.WordCountBucket(wordCount)
	}
	if quality, ok := result["quality"].(guiQualityInfo); ok {
		metric.Quality = quality.Score
		metric.FallbackRecommended = quality.NeedsFallback
	}
}

type guiQualityInfo struct {
	Score         string `json:"score"`
	WordCount     int    `json:"word_count"`
	MinWords      int    `json:"min_words"`
	NeedsFallback bool   `json:"needs_fallback"`
}

func guiQuality(wordCount int, minWords int) guiQualityInfo {
	if minWords <= 0 {
		minWords = config.DefaultMinContentLength
	}
	score := "high"
	needsFallback := false
	if wordCount == 0 {
		score = "low"
		needsFallback = true
	} else if wordCount < minWords {
		score = "low"
		needsFallback = true
	}
	return guiQualityInfo{Score: score, WordCount: wordCount, MinWords: minWords, NeedsFallback: needsFallback}
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	rawRange := r.URL.Query().Get("range")
	rawBucket := r.URL.Query().Get("bucket")
	if rawRange == "" {
		rawRange = "all"
	}
	if rawBucket == "" {
		rawBucket = "auto"
	}
	selectedRange, err := metrics.ParseRange(rawRange)
	if err != nil {
		writeError(w, apperrors.NewInputError("invalid metrics range", err.Error(), []string{"use range=1h,24h,7d,30d,all"}))
		return
	}
	selectedBucket, err := metrics.ParseBucket(rawBucket)
	if err != nil {
		writeError(w, apperrors.NewInputError("invalid metrics bucket", err.Error(), []string{"use bucket=auto,hour,day"}))
		return
	}
	snap, err := metrics.NewStore("").Snapshot(selectedRange, selectedBucket)
	if err != nil {
		writeError(w, apperrors.NewInputError("cannot load metrics", err.Error(), []string{"check metrics file permissions"}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"range":   selectedRange,
		"bucket":  selectedBucket,
		"metrics": snap,
	})
}

func (s *Server) handleMetricsReset(w http.ResponseWriter, r *http.Request) {
	if err := metrics.NewStore("").Reset(); err != nil {
		writeError(w, apperrors.NewInputError("cannot reset metrics", err.Error(), []string{"check metrics file permissions"}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	status := setupcheck.Run(setupcheck.Options{Version: s.opts.Version, SkillDir: s.opts.SkillDir})
	snap, err := metrics.NewStore("").Snapshot(metrics.RangeAll, metrics.BucketAuto)
	metricsSummary := map[string]any{
		"available": err == nil,
	}
	if err == nil {
		metricsSummary["commands"] = snap.Commands
		metricsSummary["providers"] = snap.Providers
		metricsSummary["reader_quality"] = snap.ReaderQuality
		metricsSummary["errors"] = snap.Errors
		metricsSummary["period"] = snap.Period
		metricsSummary["disabled"] = snap.Disabled
	} else {
		metricsSummary["error_category"] = "input"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             status.OK,
		"version":        s.opts.Version,
		"repository_url": repositoryURL,
		"generated_at":   time.Now(),
		"setup":          status,
		"metrics":        metricsSummary,
		"agent_guide":    buildAgentGuide(s.opts.Version, status),
	})
}

func (s *Server) handleAgentGuide(w http.ResponseWriter, r *http.Request) {
	status := setupcheck.Run(setupcheck.Options{Version: s.opts.Version, SkillDir: s.opts.SkillDir})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"guide": buildAgentGuide(s.opts.Version, status),
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		writeError(w, apperrors.NewInputError("invalid JSON request", err.Error(), []string{"send application/json"}))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var appErr *apperrors.AppError
	if apperrors.As(err, &appErr) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": appErr})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"ok": false,
		"error": map[string]any{
			"category": "internal",
			"message":  "request failed",
			"detail":   err.Error(),
		},
	})
}

func timeoutFromMS(ms int, fallback time.Duration) time.Duration {
	if ms <= 0 {
		return fallback
	}
	d := time.Duration(ms) * time.Millisecond
	if d < time.Second {
		return time.Second
	}
	if d > 60*time.Second {
		return 60 * time.Second
	}
	return d
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" && strings.TrimSpace(value) != "auto" {
			return value
		}
	}
	return ""
}
