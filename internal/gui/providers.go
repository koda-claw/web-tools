package gui

import (
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/koda-claw/web-tools/internal/config"
	apperrors "github.com/koda-claw/web-tools/internal/errors"
	"github.com/koda-claw/web-tools/internal/provider"
	"github.com/koda-claw/web-tools/internal/search"
)

type providerChoice struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type providerCatalog struct {
	OK     bool             `json:"ok"`
	Search []providerChoice `json:"search"`
	Reader []providerChoice `json:"reader"`
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, apperrors.NewInputError("cannot load provider configuration", "check the local config and env files", nil))
		return
	}
	writeJSON(w, http.StatusOK, buildProviderCatalog(*cfg))
}

func buildProviderCatalog(cfg config.Config) providerCatalog {
	catalog := providerCatalog{OK: true, Search: []providerChoice{}, Reader: []providerChoice{}}
	engines := search.NewSearchWithConfig(cfg)
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		if id != "auto" && strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := cfg.Providers[id]
		var searchAdded, readerAdded bool
		for _, capability := range p.Capabilities {
			switch capability {
			case provider.CapabilitySearch:
				if !searchAdded && (p.Type == "deepseek" || p.Type == "mcp" || engines.HasProviderAdapter(provider.Provider{ID: id, Config: p})) {
					catalog.Search = append(catalog.Search, describeProvider(id, p, p.Search, false))
					searchAdded = true
				}
			case provider.CapabilityReader:
				if !readerAdded && (id == "builtin-reader" || p.Type == "deepseek" || p.Type == "mcp") {
					catalog.Reader = append(catalog.Reader, describeProvider(id, p, p.Reader, id == "builtin-reader"))
					readerAdded = true
				}
			}
		}
	}
	return catalog
}

func describeProvider(id string, cfg config.ProviderConfig, endpoint *config.ProviderEndpointConfig, builtin bool) providerChoice {
	choice := providerChoice{ID: id, Status: "ready"}
	if !builtin && (cfg.Type == "deepseek" || cfg.Type == "mcp") {
		if !validProviderEndpoint(endpoint, cfg.Type) {
			choice.Status = "invalid_config"
			return choice
		}
	}
	// enabled_if_env 只限制自动链，不限制显式选择。
	if (cfg.AuthEnv != "" || cfg.Type == "deepseek" && !builtin) && strings.TrimSpace(os.Getenv(cfg.AuthEnv)) == "" {
		choice.Status = "auth_missing"
	}
	return choice
}

func validProviderEndpoint(endpoint *config.ProviderEndpointConfig, kind string) bool {
	if endpoint == nil {
		return false
	}
	u, err := url.Parse(endpoint.URL)
	if err != nil || u.Hostname() == "" {
		return false
	}
	if kind == "deepseek" {
		return u.Scheme == "https" && u.User == nil
	}
	return (u.Scheme == "http" || u.Scheme == "https") && strings.TrimSpace(endpoint.Tool) != ""
}
