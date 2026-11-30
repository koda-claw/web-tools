package gui

import (
	"errors"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
)

const newAPIProviderID = "deepseek-newapi"

type gatewaySetupRequest struct {
	SearchURL string `json:"search_url"`
	FetchURL  string `json:"fetch_url"`
	Replace   bool   `json:"replace"`
}

func (s *Server) handleSetupGateway(w http.ResponseWriter, r *http.Request) {
	var req gatewaySetupRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	searchURL, searchOrigin, validSearch := gatewayEndpoint(req.SearchURL, "/v1/tools/search")
	fetchURL, fetchOrigin, validFetch := gatewayEndpoint(req.FetchURL, "/v1/tools/fetch")
	if !validSearch || !validFetch || searchURL == "" && fetchURL == "" || searchOrigin != "" && fetchOrigin != "" && searchOrigin != fetchOrigin {
		writeError(w, apperrors.NewInputError("invalid gateway endpoints", "provide at least one HTTPS endpoint ending in /v1/tools/search or /v1/tools/fetch; both must use the same origin, without userinfo, query or fragment", nil))
		return
	}
	cfg := config.ProviderConfig{Type: "deepseek", AuthEnv: "NEWAPI_API_KEY", EnabledIfEnv: "NEWAPI_API_KEY"}
	if searchURL != "" {
		cfg.Capabilities = append(cfg.Capabilities, provider.CapabilitySearch)
		cfg.Search = &config.ProviderEndpointConfig{URL: searchURL}
	}
	if fetchURL != "" {
		cfg.Capabilities = append(cfg.Capabilities, provider.CapabilityReader)
		cfg.Reader = &config.ProviderEndpointConfig{URL: fetchURL}
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	active, err := config.Load()
	if err != nil {
		writeError(w, apperrors.NewInputError("cannot load configuration", "check local configuration and env files", nil))
		return
	}
	if config.ProviderHasOverride(newAPIProviderID) {
		writeError(w, apperrors.NewInputError("gateway is managed by an override", "edit the existing project or WEB_TOOLS_CONFIG provider instead", nil))
		return
	}
	if searchURL == "" && (active.Search.DefaultProvider == newAPIProviderID || slices.Contains(active.Search.DefaultProviderChain, newAPIProviderID)) ||
		fetchURL == "" && (active.Reader.DefaultProvider == newAPIProviderID || slices.Contains(active.Reader.DefaultProviderChain, newAPIProviderID)) {
		writeError(w, apperrors.NewInputError("gateway capability is in use", "keep the required endpoint or update the relevant default provider and chain first", nil))
		return
	}
	err = config.SaveUserProvider(newAPIProviderID, cfg, req.Replace)
	switch {
	case errors.Is(err, config.ErrProviderExists):
		writeError(w, apperrors.NewInputError("gateway already exists", "confirm replacement and provide all endpoints you want to keep", nil))
	case errors.Is(err, config.ErrProviderType):
		writeError(w, apperrors.NewInputError("provider ID is already in use", "resolve the conflicting provider in the user configuration", nil))
	case err != nil:
		writeError(w, apperrors.NewInputError("cannot save gateway", "check the user configuration and directory permissions", nil))
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": newAPIProviderID})
	}
}

func gatewayEndpoint(value, suffix string) (endpoint, origin string, valid bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "", true
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(value, "#") || !strings.HasSuffix(u.EscapedPath(), suffix) {
		return "", "", false
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return u.String(), strings.ToLower(u.Hostname()) + ":" + port, true
}

// 本机监听模式下，Origin 和 Host 一致仍不足以拦截非本机域名。
func (s *Server) settingsWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		origin := r.Header.Get("Origin")
		host, _, splitErr := net.SplitHostPort(r.Host)
		if splitErr != nil {
			host = strings.TrimPrefix(strings.TrimSuffix(r.Host, "]"), "[")
		}
		foreignHost := isLocalSettingsHost(s.opts.Host) && !isLocalSettingsHost(host)
		if foreignHost || err != nil || mediaType != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" || origin != "" && origin != "http://"+r.Host {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": map[string]string{"message": "settings require a same-origin JSON request to a trusted host"}})
			return
		}
		next(w, r)
	}
}

func isLocalSettingsHost(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}
