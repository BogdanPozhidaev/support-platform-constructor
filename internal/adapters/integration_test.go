package adapters

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestVerifiedWebhookSocketAndReceiver(t *testing.T) {
	const secret = "synthetic-webhook-proof"
	const event = "synthetic-event"
	var processed, observed atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/receive", http.StatusTemporaryRedirect)
			return
		}
		body, err := io.ReadAll(r.Body)
		stamp := r.Header.Get("X-Support-Timestamp")
		proof := webhookSignature(secret, stamp, body)
		if err != nil || len(stamp) == 0 || !hmac.Equal([]byte(proof), []byte(r.Header.Get("X-Support-Signature"))) ||
			r.Header.Get("X-Event-ID") != event || string(body) != "{\"event_id\":\"synthetic-event\"}" {
			w.WriteHeader(422)
			return
		}
		processed.CompareAndSwap(0, 1)
		w.WriteHeader(204)
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	resolve := func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	dials := 0
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "93.184.216.34:443" {
			return nil, fmt.Errorf("dial did not pin the resolved address")
		}
		dials++
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	conf := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	url := "https://example.com/receive"
	redirect := "https://example.com/redirect"
	hook := NewWebhooks(url + "," + redirect)
	client := webhookClient(resolve, dial, conf)
	for range 2 {
		if err := hook.deliver(t.Context(), client, url, event, secret, []byte("{\"event_id\":\"synthetic-event\"}")); err != nil {
			t.Fatal(err)
		}
	}
	if err := hook.deliver(t.Context(), client, redirect, event, secret, nil); err == nil || observed.Load() != 3 || processed.Load() != 1 {
		t.Fatal("redirect or duplicate delivery violated the receiver contract")
	}
	blocked := webhookClient(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("127.0.0.1")}, nil
	}, dial, conf)
	if err := hook.deliver(t.Context(), blocked, url, event, secret, nil); err == nil || dials != 3 {
		t.Fatal("mixed DNS results reached a socket")
	}
}

func TestSMTPRequiresTrustedSTARTTLS(t *testing.T) {
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	defer cert.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var encryptedDelivery atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 2 {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serveSMTP(conn, cert.TLS.Certificates, &encryptedDelivery)
		}
	}()
	mail := SMTP{Addr: listener.Addr().String(), From: "sender@example.invalid", User: "test-mail", Password: "synthetic-smtp-pass"}
	if err = mail.Send(t.Context(), "recipient@example.invalid", "invite", "synthetic-proof"); err == nil {
		t.Fatal("SMTP incorrectly accepted an untrusted certificate")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	mail.TLSConfig = &tls.Config{RootCAs: roots}
	if err = mail.Send(t.Context(), "recipient@example.invalid", "invite", "synthetic-proof"); err != nil {
		t.Fatal("verified STARTTLS SMTP failed", err)
	}
	<-done
	if !encryptedDelivery.Load() {
		t.Fatal("SMTP delivery did not authenticate and transfer data inside TLS")
	}
}

func serveSMTP(conn net.Conn, certs []tls.Certificate, encrypted *atomic.Bool) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "220 test.local SMTP\r\n")
	reader := bufio.NewReader(conn)
	secure, authenticated, data := false, false, false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		if data {
			if line == ".\r\n" {
				encrypted.Store(secure && authenticated)
				_, _ = io.WriteString(conn, "250 accepted\r\n")
				return
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "EHLO"):
			if secure {
				_, _ = io.WriteString(conn, "250-test.local\r\n250 AUTH PLAIN\r\n")
			} else {
				_, _ = io.WriteString(conn, "250-test.local\r\n250 STARTTLS\r\n")
			}
		case strings.HasPrefix(line, "STARTTLS"):
			_, _ = io.WriteString(conn, "220 ready\r\n")
			encryptedConn := tls.Server(conn, &tls.Config{Certificates: certs, MinVersion: tls.VersionTLS12})
			if err = encryptedConn.Handshake(); err != nil {
				return
			}
			conn, reader, secure = encryptedConn, bufio.NewReader(encryptedConn), true
		case strings.HasPrefix(line, "AUTH PLAIN") && secure:
			plain, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(line, "AUTH PLAIN")))
			authenticated = err == nil && string(plain) == "\x00test-mail\x00synthetic-smtp-pass"
			if !authenticated {
				_, _ = io.WriteString(conn, "535 invalid authentication\r\n")
				return
			}
			_, _ = io.WriteString(conn, "235 authenticated\r\n")
		case strings.HasPrefix(line, "DATA") && authenticated:
			data = true
			_, _ = io.WriteString(conn, "354 send data\r\n")
		case strings.HasPrefix(line, "MAIL FROM:") || strings.HasPrefix(line, "RCPT TO:"):
			_, _ = io.WriteString(conn, "250 accepted\r\n")
		default:
			_, _ = io.WriteString(conn, "500 unexpected command\r\n")
			return
		}
	}
}
