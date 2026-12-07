package ingress

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
)

// ParseTrusted accepts only explicit proxy networks. An empty value means
// the ingress derives the client exclusively from the connection.
func ParseTrusted(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var trusted []netip.Prefix
	for item := range strings.SplitSeq(raw, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(item))
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() || prefix != prefix.Masked() {
			return nil, fmt.Errorf("invalid trusted proxy CIDR")
		}
		trusted = append(trusted, prefix)
	}
	return trusted, nil
}

func allowedProxy(peer netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(peer) {
			return true
		}
	}
	return false
}

func client(r *http.Request, trusted []netip.Prefix) (netip.Addr, error) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, err
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, err
	}
	peer = peer.Unmap()
	if !allowedProxy(peer, trusted) {
		return peer, nil
	}
	header := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if len(header) > 1024 || strings.Count(header, ",") >= 16 {
		return netip.Addr{}, fmt.Errorf("forwarding chain exceeds limit")
	}
	hops := strings.Split(header, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		ip = ip.Unmap()
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return netip.Addr{}, fmt.Errorf("invalid forwarding address")
		}
		if !allowedProxy(ip, trusted) {
			return ip, nil
		}
	}
	return netip.Addr{}, fmt.Errorf("no client in forwarding chain")
}

func New(upstream *url.URL, assets fs.FS, trusted []netip.Prefix) http.Handler {
	proxy := &httputil.ReverseProxy{Rewrite: func(req *httputil.ProxyRequest) {
		req.SetURL(upstream)
		req.Out.Header.Del("X-Real-IP")
		req.Out.Header.Set("X-Real-IP", req.In.Header.Get("X-Real-IP"))
	}}
	files := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/"), strings.HasPrefix(r.URL.Path, "/ingress/telegram/"), strings.HasPrefix(r.URL.Path, "/health/"), r.URL.Path == "/openapi.json":
			ip, err := client(r, trusted)
			if err != nil {
				http.Error(w, "invalid forwarding chain", http.StatusBadRequest)
				return
			}
			sanitized := r.Clone(r.Context())
			sanitized.Header.Del("Forwarded")
			sanitized.Header.Del("X-Forwarded-For")
			sanitized.Header.Del("X-Forwarded-Host")
			sanitized.Header.Del("X-Forwarded-Proto")
			sanitized.Header.Set("X-Real-IP", ip.String())
			proxy.ServeHTTP(w, sanitized)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		if info, err := fs.Stat(assets, name); err == nil && info.Mode().IsRegular() {
			files.ServeHTTP(w, r)
			return
		}
		if name != "" && name != "projects" && !strings.HasPrefix(name, "p/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		index, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			http.Error(w, "web admin unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = w.Write(index)
		}
	})
}
