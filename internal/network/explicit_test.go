package network

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestExplicitApplicationProxyRoutesExternalAndKeepsPrivateDirect(t *testing.T) {
	t.Cleanup(func() { ConfigureExplicitProxy("", "") })
	var via atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { via.Add(1); fmt.Fprint(w, "via-local-proxy:"+r.URL.Host) }))
	defer proxy.Close()
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "private-direct") }))
	defer direct.Close()
	if err := ConfigureExplicitProxy(proxy.URL, proxy.URL, "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Transport: Transport()}
	for _, test := range []struct{ url, want string }{{"http://198.51.100.10/test", "via-local-proxy:198.51.100.10"}, {direct.URL, "private-direct"}} {
		r, err := c.Get(test.url)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if string(b) != test.want {
			t.Fatalf("%s != %s", b, test.want)
		}
	}
	if via.Load() != 1 {
		t.Fatalf("private traffic used proxy: %d", via.Load())
	}
	for _, host := range []string{"127.0.0.1", "192.168.1.12", "10.0.0.2", "172.16.0.1", "[::1]", "printer.local", "host.internal", "localhost", "203.0.113.5"} {
		r, _ := http.NewRequest("GET", "http://"+host+"/", nil)
		got, err := Default.Proxy(r)
		if err != nil || got != nil {
			t.Fatalf("direct target %s used proxy %v %v", host, got, err)
		}
	}
	r, _ := http.NewRequest("GET", "https://198.51.100.10/test", nil)
	u, err := Default.Proxy(r)
	if err != nil || u == nil || u.String() != proxy.URL {
		t.Fatal(u, err)
	}
	if !IsExplicitProxyEndpoint(strings.TrimPrefix(proxy.URL, "http://")) || IsExplicitProxyEndpoint("127.0.0.1:1") {
		t.Fatal("proxy hop confused with arbitrary loopback")
	}
	t.Log("external HTTP hits actual local proxy; private TCP stays direct; HTTPS selection and NO_PROXY respected")
}
func TestExplicitProxyRejectsRemoteCredentialsAndLeavesPreviousPolicyUntouched(t *testing.T) {
	t.Cleanup(func() { ConfigureExplicitProxy("", "") })
	ConfigureExplicitProxy("", "")
	for _, raw := range []string{"socks5://127.0.0.1:7890", "http://public.example:7890", "http://192.168.1.1:7890", "http://user:secret@127.0.0.1:7890", "http://127.0.0.1:7890/path", "http://127.0.0.1:99999", "http://127.0.0.1:0"} {
		if err := ConfigureExplicitProxy(raw, raw); err == nil {
			t.Fatalf("accepted unsafe endpoint %s", raw)
		}
	}
	if ExplicitProxyEnabled() {
		t.Fatal("failed edits modified policy")
	}
}
