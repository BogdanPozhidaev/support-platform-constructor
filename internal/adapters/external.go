package adapters

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"supportplatform/internal/application"
)

type Telegram struct {
	PublicURL string
	Client    *http.Client
}

var botToken = regexp.MustCompile("^[0-9]{5,20}:[A-Za-z0-9_-]{20,100}$")

type result struct {
	OK         bool            `json:"ok"`
	Result     json.RawMessage `json:"result"`
	ErrorCode  int             `json:"error_code"`
	Parameters struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (t Telegram) call(ctx context.Context, token, method string, body any) (result, error) {
	var x result
	if !botToken.MatchString(token) {
		return x, errors.New("invalid bot credential")
	}
	payload, e := json.Marshal(body)
	if e != nil {
		return x, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(payload))
	if e != nil {
		return x, errors.New("channel request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := t.Client.Do(req)
	if e != nil {
		return x, errors.New("channel unavailable")
	}
	defer res.Body.Close()
	e = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&x)
	if e != nil || !x.OK {
		return x, errors.New("channel refused")
	}
	return x, nil
}
func (t Telegram) Identify(ctx context.Context, token string) (string, error) {
	x, e := t.call(ctx, token, "getMe", struct{}{})
	if e != nil {
		return "", e
	}
	var b struct {
		ID    int64
		IsBot bool `json:"is_bot"`
	}
	if json.Unmarshal(x.Result, &b) != nil || !b.IsBot || b.ID <= 0 {
		return "", errors.New("invalid bot")
	}
	return strconv.FormatInt(b.ID, 10), nil
}
func (t Telegram) Configure(ctx context.Context, token, route, proof string) error {
	u, e := url.Parse(t.PublicURL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" {
		return errors.New("public HTTPS endpoint required")
	}
	_, e = t.call(ctx, token, "setWebhook", map[string]any{"url": strings.TrimRight(t.PublicURL, "/") + "/ingress/telegram/" + route, "secret_token": proof, "allowed_updates": []string{"message"}})
	return e
}
func (t Telegram) Send(ctx context.Context, token, chat, text string) (string, error) {
	x, e := t.call(ctx, token, "sendMessage", map[string]any{"chat_id": chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true}})
	if e == nil {
		return "delivered", nil
	}
	if x.ErrorCode == 429 && x.Parameters.RetryAfter <= 60 {
		return "retry", e
	}
	if x.ErrorCode >= 400 && x.ErrorCode < 500 {
		return "failed", e
	}
	return "unknown", e
}

type ObjectStore struct {
	client *minio.Client
	bucket string
}

func NewObjects(endpoint, bucket, access, secret string, secure bool) (*ObjectStore, error) {
	c, e := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Secure: secure})
	if e != nil {
		return nil, e
	}
	return &ObjectStore{c, bucket}, nil
}
func (o *ObjectStore) Put(ctx context.Context, k string, v []byte) error {
	_, e := o.client.PutObject(ctx, o.bucket, k, bytes.NewReader(v), int64(len(v)), minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return e
}
func (o *ObjectStore) Get(ctx context.Context, k string) ([]byte, error) {
	v, e := o.client.GetObject(ctx, o.bucket, k, minio.GetObjectOptions{})
	if e != nil {
		return nil, e
	}
	defer v.Close()
	b, e := io.ReadAll(io.LimitReader(v, application.MaxFile+1))
	if len(b) > application.MaxFile {
		return nil, errors.New("object too large")
	}
	return b, e
}
func (o *ObjectStore) Delete(ctx context.Context, k string) error {
	return o.client.RemoveObject(ctx, o.bucket, k, minio.RemoveObjectOptions{})
}

type Clamd struct{ Addr string }

func (c Clamd) Check(ctx context.Context, b []byte) error {
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, e := d.DialContext(ctx, "tcp", c.Addr)
	if e != nil {
		return e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	var request bytes.Buffer
	request.WriteString("zINSTREAM\x00")
	_ = binary.Write(&request, binary.BigEndian, uint32(len(b)))
	request.Write(b)
	request.Write([]byte{0, 0, 0, 0})
	if _, e = io.Copy(conn, &request); e != nil {
		return e
	}
	resp, e := io.ReadAll(io.LimitReader(conn, 2048))
	if e != nil {
		return e
	}
	s := strings.TrimRight(string(resp), "\x00\r\n")
	if s == "stream: OK" {
		return nil
	}
	if strings.HasSuffix(s, " FOUND") {
		return application.ErrInfected
	}
	return errors.New("scanner inconclusive")
}

type SMTP struct {
	Addr, From, User, Password string
	Local                      bool
	TLSConfig                  *tls.Config
}

func (m SMTP) Send(ctx context.Context, to, kind, value string) error {
	host, _, e := net.SplitHostPort(m.Addr)
	if e != nil {
		return e
	}
	conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", m.Addr)
	if e != nil {
		return e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	c, e := smtp.NewClient(conn, host)
	if e != nil {
		return e
	}
	defer c.Close()
	if !m.Local {
		config := &tls.Config{MinVersion: tls.VersionTLS12}
		if m.TLSConfig != nil {
			config = m.TLSConfig.Clone()
		}
		config.ServerName = host
		config.MinVersion = max(config.MinVersion, tls.VersionTLS12)
		if e = c.StartTLS(config); e != nil {
			return e
		}
	}
	if m.User != "" {
		if e = c.Auth(smtp.PlainAuth("", m.User, m.Password, host)); e != nil {
			return e
		}
	}
	if e = c.Mail(m.From); e != nil {
		return e
	}
	if e = c.Rcpt(to); e != nil {
		return e
	}
	w, e := c.Data()
	if e != nil {
		return e
	}
	_, e = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: Support Platform %s\r\n\r\n%s\r\n", m.From, to, kind, value)
	if e != nil {
		return e
	}
	return w.Close()
}
