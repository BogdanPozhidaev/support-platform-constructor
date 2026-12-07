package ingress

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

func TestForwardingChain(t *testing.T) {
	trusted, err := ParseTrusted("192.0.2.10/32,2001:db8:1::/64")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []string{"0.0.0.0/0", "::/0", "192.0.2.10/24", "proxy", "192.0.2.10/32,"} {
		if _, err := ParseTrusted(cfg); err == nil {
			t.Fatal("invalid proxy configuration accepted")
		}
	}
	for _, test := range []struct{ peer, chain, client string }{
		{"10.0.0.10:1", "192.0.2.99", "10.0.0.10"},
		{"[2001:db8::8]:1", "192.0.2.99", "2001:db8::8"},
		{"192.0.2.10:1", "192.0.2.99, 198.51.100.27", "198.51.100.27"},
		{"192.0.2.10:1", "2001:db8::8, 2001:db8:1::1", "2001:db8::8"},
		{"192.0.2.10:1", "2001:db8:1::1", ""},
		{"192.0.2.10:1", "invalid address", ""},
		{"192.0.2.10:1", "", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = test.peer
		req.Header.Set("X-Forwarded-For", test.chain)
		req.Header.Set("Forwarded", "for=192.0.2.90")
		req.Header.Set("X-Real-IP", "192.0.2.92")
		got, err := client(req, trusted)
		if (test.client == "") != (err != nil) || err == nil && got.String() != test.client {
			t.Errorf("client address does not match the configured proxy boundary")
		}
	}
}

func TestTLSIngressSanitizesHeadersAndServesSPA(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if netip.MustParseAddr(r.Header.Get("X-Real-IP")).IsLoopback() &&
			r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("Forwarded") == "" {
			w.WriteHeader(204)
			return
		}
		w.WriteHeader(422)
	}))
	defer api.Close()
	upstream, err := url.Parse(api.URL)
	if err != nil {
		t.Fatal(err)
	}
	root := fstest.MapFS{"index.html": {Data: []byte("<html>isolated fixture</html>")}}
	proxy := httptest.NewTLSServer(New(upstream, root, nil))
	defer proxy.Close()

	req, err := http.NewRequest(http.MethodGet, proxy.URL+"/v1/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Forwarded", "for=192.0.2.50")
	req.Header.Set("X-Forwarded-For", "192.0.2.50")
	req.Header.Set("X-Real-IP", "192.0.2.50")
	response, err := proxy.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal("TLS ingress did not normalize the upstream headers")
	}
	response, err = proxy.Client().Get(proxy.URL + "/p/synthetic/tickets")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 || !strings.Contains(response.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("SPA route did not serve HTML with CSP")
	}
}
