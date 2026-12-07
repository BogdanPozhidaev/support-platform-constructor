package adapters

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"supportplatform/internal/security"
)

func TestRestrictedDestinations(t *testing.T) {
	h := NewWebhooks("https://events.example.invalid/receive")
	if !h.Allowed("https://events.example.invalid/receive") || h.Allowed("https://events.example.invalid/other") {
		t.Fatal("destination scope")
	}
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "::1", "10.0.0.1", "100.64.0.1", "::ffff:192.168.0.1"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Fatal("expected blocked address")
		}
	}
	if NewWebhooks("https://127.0.0.1/events").Allowed("https://127.0.0.1/events") {
		t.Fatal("allowlisting cannot enable a private receiver")
	}
}
func TestWebhookSignature(t *testing.T) {
	const secret = "synthetic-signing-key"
	body := []byte(`{"event_id":"fixture-event"}`)
	const expected = "bf29774691dc6a85bc35f935265d62b535325357b9772bce3e39544befba79c4"
	if got := webhookSignature(secret, "1780000000", body); got != expected {
		t.Fatal("event signature differs from the HMAC-SHA256 contract")
	}
	if webhookSignature(secret, "1780000001", body) == expected ||
		webhookSignature(secret, "1780000000", []byte(`{"event_id":"different-event"}`)) == expected {
		t.Fatal("signature must cover the delivery timestamp and signed event ID")
	}
}
func TestClamdStream(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	done := make(chan bool, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			done <- false
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		prefix := make([]byte, 10)
		_, e = io.ReadFull(c, prefix)
		var length uint32
		binary.Read(c, binary.BigEndian, &length)
		if e != nil || string(prefix) != "zINSTREAM\x00" || length != 3 {
			done <- false
			return
		}
		body := make([]byte, 7)
		io.ReadFull(c, body)
		io.WriteString(c, "stream: OK\x00")
		done <- bytes.Equal(body, []byte{1, 2, 3, 0, 0, 0, 0})
	}()
	e = (Clamd{ln.Addr().String()}).Check(context.Background(), []byte{1, 2, 3})
	if e != nil || !<-done {
		t.Fatal("clamd protocol", e)
	}
}
func TestLocalServices(t *testing.T) {
	pass := os.Getenv("SUPPORT_TEST_S3_SECRET")
	if pass == "" {
		t.Skip("requires local object store and Mailpit")
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	endpoint := os.Getenv("SUPPORT_TEST_S3_ENDPOINT")
	if endpoint == "" {
		endpoint = "127.0.0.1:59000"
	}
	smtpAddress := os.Getenv("SUPPORT_TEST_SMTP_ADDR")
	if smtpAddress == "" {
		smtpAddress = "127.0.0.1:51025"
	}
	store, e := NewObjects(endpoint, "support-private", "app-storage", pass, false)
	if e != nil {
		t.Fatal(e)
	}
	k := "verification/" + security.Token()
	raw := []byte("synthetic private object")
	if e = store.Put(ctx, k, raw); e != nil {
		t.Fatal(e)
	}
	defer store.Delete(ctx, k)
	b, e := store.Get(ctx, k)
	if e != nil || !bytes.Equal(b, raw) {
		t.Fatal("object round trip", e)
	}
	resp, e := http.Get("http://" + endpoint + "/support-private/" + k)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		t.Fatal("anonymous bucket read")
	}
	m := SMTP{Addr: smtpAddress, From: "support@example.invalid", Local: true}
	if e = m.Send(ctx, "smoke@example.invalid", "test", "synthetic delivery test"); e != nil {
		t.Fatal(e)
	}
}
func TestTelegramNormalizationOfErrors(t *testing.T) {
	for _, c := range []struct {
		status     int
		body, want string
	}{{200, `{"ok":true,"result":{}}`, "delivered"}, {429, `{"ok":false,"error_code":429,"parameters":{"retry_after":1}}`, "retry"}, {503, "unavailable", "unknown"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(c.status); io.WriteString(w, c.body) }))
		client := srv.Client()
		base := client.Transport
		client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			req.URL.Scheme = "http"
			req.URL.Host = strings.TrimPrefix(srv.URL, "http://")
			return base.RoundTrip(req)
		})
		tg := Telegram{Client: client}
		state, _ := tg.Send(context.Background(), "123456:"+security.Token(), "test-chat", "test")
		srv.Close()
		if state != c.want {
			t.Fatal(state)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
