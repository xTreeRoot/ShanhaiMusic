package nas

import (
	"encoding/json"
	"mygo-music/internal/network"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

type appNetwork struct {
	Enabled bool   `json:"enabled"`
	HTTP    string `json:"http"`
	HTTPS   string `json:"https"`
	NoProxy string `json:"noProxy"`
	policy  *network.ExplicitProxy
}

func (u *user) loadNetwork() error {
	data, err := os.ReadFile(filepath.Join(u.dir, "network.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg appNetwork
	if err = json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	cfg.policy, err = network.NewExplicitProxy(cfg.HTTP, cfg.HTTPS, cfg.NoProxy)
	if err == nil {
		u.network.Store(&cfg)
	}
	return err
}
func (u *user) proxy(r *http.Request) (*url.URL, error) {
	if cfg := u.network.Load(); cfg != nil {
		if !cfg.Enabled || cfg.policy == nil {
			return nil, nil
		}
		return cfg.policy.Proxy(r)
	}
	return network.Default.Proxy(r)
}
func (u *user) networkEndpoint(address string) bool {
	if cfg := u.network.Load(); cfg != nil {
		if !cfg.Enabled || cfg.policy == nil {
			return false
		}
		for _, p := range []*url.URL{cfg.policy.HTTP, cfg.policy.HTTPS} {
			if p != nil && p.Host == address {
				return true
			}
		}
		return false
	}
	return network.IsExplicitProxyEndpoint(address)
}
func (u *user) networkTransport() *http.Transport {
	t := network.Transport()
	t.Proxy = u.proxy
	return t
}
func (s *Server) networkAPI(w http.ResponseWriter, r *http.Request, u *user) {
	if r.Method == "POST" {
		var input appNetwork
		if decode(w, r, &input) != nil {
			problem(w, 400, "invalid application proxy settings")
			return
		}
		if len(input.HTTP) > 256 || len(input.HTTPS) > 256 || len(input.NoProxy) > 4096 {
			problem(w, 400, "proxy configuration too long")
			return
		}
		p, err := network.NewExplicitProxy(input.HTTP, input.HTTPS, input.NoProxy)
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
		if input.Enabled && p == nil {
			problem(w, 400, "an enabled proxy needs a local endpoint")
			return
		}
		input.policy = p
		u.networkMu.Lock()
		defer u.networkMu.Unlock()
		if err = atomicJSON(filepath.Join(u.dir, "network.json"), input); err != nil {
			problem(w, 500, "cannot save application proxy")
			return
		}
		u.network.Store(&input)
	} else if r.Method != "GET" {
		problem(w, 405, "method not allowed")
		return
	}
	cfg := u.network.Load()
	result := map[string]any{"explicitProxy": network.ExplicitProxyEnabled(), "inherited": cfg == nil, "localAlwaysDirect": true, "http": "", "https": "", "noProxy": ""}
	if cfg != nil {
		result["explicitProxy"] = cfg.Enabled
		result["http"] = cfg.HTTP
		result["https"] = cfg.HTTPS
		result["noProxy"] = cfg.NoProxy
	}
	reply(w, result)
}
