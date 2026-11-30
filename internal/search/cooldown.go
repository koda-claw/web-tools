package search

import (
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 同一源站可能跨路径、别名和凭据共享额度，因此只使用规范化后的源站地址。
func searchCooldownKey(engine Engine) string {
	var endpoint string
	switch e := engine.(type) {
	case *deepSeekSearchEngine:
		endpoint = e.endpoint
	case *mcpSearchEngine:
		endpoint = e.endpoint
	case *SearXNGEngine:
		endpoint = e.baseURL
	case *DuckDuckGoEngine:
		endpoint = ddgLiteURL
	case *BingEngine:
		endpoint = e.baseURL
	case *BaiduEngine:
		endpoint = e.baseURL
	case *SogouEngine:
		endpoint = e.baseURL
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "engine:" + engine.Name()
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	return "origin:" + u.Scheme + "://" + net.JoinHostPort(host, port)
}

const defaultProviderCooldown = 10 * time.Minute

var defaultSearchCooldowns = newSearchCooldowns(defaultProviderCooldown)

type searchCooldowns struct {
	mu       sync.Mutex
	until    map[string]time.Time
	duration time.Duration
	now      func() time.Time
}

func newSearchCooldowns(duration time.Duration) *searchCooldowns {
	return &searchCooldowns{
		until:    map[string]time.Time{},
		duration: duration,
		now:      time.Now,
	}
}

func (c *searchCooldowns) active(key string) (time.Duration, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.until[key]
	if !ok {
		return 0, false
	}
	remaining := time.Until(until)
	if c.now != nil {
		remaining = until.Sub(c.now())
	}
	if remaining <= 0 {
		delete(c.until, key)
		return 0, false
	}
	return remaining, true
}

func (c *searchCooldowns) mark(key string) time.Duration {
	if c == nil || c.duration <= 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.now != nil {
		now = c.now()
	}
	// 配置换源后，旧条目可能不再被 active 访问。
	for k, until := range c.until {
		if !until.After(now) {
			delete(c.until, k)
		}
	}
	c.until[key] = now.Add(c.duration)
	return c.duration
}
