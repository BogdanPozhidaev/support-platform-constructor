package adapters

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Destinations are deployment-owned exact URLs. Tenant input can select only a registered endpoint.
type Webhooks struct{ Destinations map[string]bool }

func (h Webhooks) Allowed(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || !h.Destinations[raw] || u.Scheme != "https" || u.User != nil || u.ForceQuery ||
		u.RawQuery != "" || strings.Contains(raw, "#") || u.Hostname() == "" || u.Port() != "" && u.Port() != "443" {
		return false
	}
	addr, err := netip.ParseAddr(u.Hostname())
	if err == nil {
		return publicIP(addr)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for _, local := range []string{"localhost", "local", "internal", "home.arpa", "localdomain", "lan"} {
		if host == local || strings.HasSuffix(host, "."+local) {
			return false
		}
	}
	dot := strings.LastIndexByte(host, '.')
	return dot > 0 && dot < len(host)-1 && host[dot+1] >= 'a' && host[dot+1] <= 'z'
}

var nonPublicNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"), netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("fec0::/10"),
}

func publicIP(a netip.Addr) bool {
	a = a.Unmap()
	if a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, network := range nonPublicNetworks {
		if network.Contains(a) {
			return false
		}
	}
	return true
}
func (h Webhooks) Deliver(ctx context.Context, raw, event, secret string, payload []byte) error {
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	client := webhookClient(net.DefaultResolver.LookupNetIP, dialer.DialContext, nil)
	defer client.CloseIdleConnections()
	return h.deliver(ctx, client, raw, event, secret, payload)
}

func webhookClient(
	lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error),
	config *tls.Config,
) *http.Client {
	if config == nil {
		config = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	tr := &http.Transport{
		DisableKeepAlives:      true,
		TLSClientConfig:        config,
		TLSHandshakeTimeout:    4 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		MaxResponseHeaderBytes: 16 << 10,
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := lookup(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("destination unavailable")
		}
		for _, ip := range ips {
			if !publicIP(ip) {
				return nil, errors.New("invalid destination")
			}
		}
		return dial(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}
	return &http.Client{Transport: tr, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (h Webhooks) deliver(ctx context.Context, client *http.Client, raw, event, secret string, payload []byte) error {
	if !h.Allowed(raw) {
		return errors.New("destination disabled")
	}
	req, e := http.NewRequestWithContext(ctx, "POST", raw, bytes.NewReader(payload))
	if e != nil {
		return e
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("X-Support-Signature", webhookSignature(secret, ts, payload))
	req.Header.Set("X-Support-Timestamp", ts)
	req.Header.Set("X-Event-ID", event)
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return errors.New("dispatch failed")
	}
	res.Body.Close()
	if res.StatusCode/100 != 2 {
		return errors.New("delivery not acknowledged")
	}
	return nil
}
func webhookSignature(secret, timestamp string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
func NewWebhooks(raw string) Webhooks {
	h := Webhooks{make(map[string]bool)}
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			h.Destinations[s] = true
		}
	}
	return h
}
