package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSUsesExplicitOriginWithoutCredentials(t *testing.T) {
	const origin = "https://preproduction.example.invalid"
	handler := (API{Origin: origin}).Handler()
	for _, sample := range []struct {
		origin string
		status int
	}{{origin, http.StatusNoContent}, {"https://unknown.example.invalid", http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodOptions, "/v1/projects", nil)
		req.Header.Set("Origin", sample.origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != sample.status || rr.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Fatal("unexpected browser origin policy")
		}
		if rr.Code == http.StatusNoContent && rr.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Fatal("configured browser origin was not preserved")
		}
	}
}

func TestClientIPTrustBoundary(t *testing.T) {
	request := httptest.NewRequest("GET", "/openapi.json", nil)
	request.RemoteAddr = "127.0.0.1:8080"
	request.Header.Set("X-Real-IP", "192.0.2.21")
	if got, ok := (API{}).clientIP(request); !ok || got != "127.0.0.1" {
		t.Fatal("direct mode must use the peer address")
	}
	api := API{TrustLoopbackClientIP: true}
	if got, ok := api.clientIP(request); !ok || got != "192.0.2.21" {
		t.Fatal("loopback ingress did not preserve the client address")
	}
	request.Header.Set("X-Real-IP", "192.0.2.22")
	if got, ok := api.clientIP(request); !ok || got != "192.0.2.22" {
		t.Fatal("different clients share a single address behind the proxy")
	}
	request.Header.Add("X-Real-IP", "192.0.2.23")
	if _, ok := api.clientIP(request); ok {
		t.Fatal("duplicate client addresses must be rejected")
	}
	request.Header.Set("X-Real-IP", "192.0.2.22")
	request.RemoteAddr = "192.0.2.5:8080"
	if _, ok := api.clientIP(request); ok {
		t.Fatal("forwarded client address accepted from outside the configured boundary")
	}
	request.RemoteAddr = "[::1]:8080"
	request.Header.Del("X-Real-IP")
	if _, ok := api.clientIP(request); ok {
		t.Fatal("ingress requests require a trusted client address")
	}
}
