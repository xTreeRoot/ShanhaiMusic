package network

import (
	"errors"
	"golang.org/x/net/http/httpproxy"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
)

// ExplicitProxy is an opt-in, application-only HTTP proxy. It never changes
// system settings, and local/private destinations are always direct.
type ExplicitProxy struct {
	HTTP, HTTPS *url.URL
	selectProxy func(*url.URL) (*url.URL, error)
}

var explicit atomic.Pointer[ExplicitProxy]

func proxyEndpoint(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("proxy must be a local HTTP(S) origin without credentials or path")
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || (u.Port() == "" || u.Port() == "0") {
		return nil, errors.New("proxy must use a literal loopback IP and explicit port")
	}
	if _, err = net.ResolveTCPAddr("tcp", u.Host); err != nil {
		return nil, errors.New("invalid proxy port")
	}
	return u, nil
}

// ConfigureExplicitProxy is called before starting an application instance.
// Empty values disable the opt-in and preserve desktop allowlist semantics.
func ConfigureExplicitProxy(httpURL, httpsURL string, bypass ...string) error {
	p, err := NewExplicitProxy(httpURL, httpsURL, bypass...)
	if err == nil {
		explicit.Store(p)
	}
	return err
}

// NewExplicitProxy validates an independent application/user policy. It does
// not mutate the global desktop policy or the computer's network settings.
func NewExplicitProxy(httpURL, httpsURL string, bypass ...string) (*ExplicitProxy, error) {
	h, err := proxyEndpoint(strings.TrimSpace(httpURL))
	if err != nil {
		return nil, err
	}
	s, err := proxyEndpoint(strings.TrimSpace(httpsURL))
	if err != nil {
		return nil, err
	}
	if h == nil && s == nil {
		return nil, nil
	}
	noProxy := ""
	if len(bypass) > 0 {
		noProxy = bypass[0]
	}
	selector := (&httpproxy.Config{HTTPProxy: httpURL, HTTPSProxy: httpsURL, NoProxy: noProxy}).ProxyFunc()
	return &ExplicitProxy{HTTP: h, HTTPS: s, selectProxy: selector}, nil
}

func localDestination(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
	}
	return host == "localhost" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal")
}
func (p *ExplicitProxy) Proxy(r *http.Request) (*url.URL, error) {
	if localDestination(r.URL.Hostname()) {
		return nil, nil
	}
	// A local DNS alias must not send LAN traffic or credentials to an exit proxy.
	if ips, err := net.LookupIP(r.URL.Hostname()); err == nil {
		for _, ip := range ips {
			if localDestination(ip.String()) {
				return nil, nil
			}
		}
	}
	return p.selectProxy(r.URL)
}
func ExplicitProxyEnabled() bool { return explicit.Load() != nil }

// IsExplicitProxyEndpoint permits only the configured loopback transport hop.
func IsExplicitProxyEndpoint(address string) bool {
	p := explicit.Load()
	if p == nil {
		return false
	}
	for _, u := range []*url.URL{p.HTTP, p.HTTPS} {
		if u != nil && u.Host == address {
			return true
		}
	}
	return false
}
