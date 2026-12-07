package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"supportplatform/internal/application"
	"supportplatform/internal/security"
)

type mailbox struct{ last string }

func (m *mailbox) Send(_ context.Context, _, _, proof string) error { m.last = proof; return nil }

type channel struct {
	proof string
	sends int
}

func (c *channel) Identify(context.Context, string) (string, error)  { return security.Token(), nil }
func (c *channel) Configure(_ context.Context, _, _, p string) error { c.proof = p; return nil }
func (c *channel) Send(context.Context, string, string, string) (string, error) {
	c.sends++
	return "unknown", errors.New("timeout")
}

type blobs map[string][]byte

func (b blobs) Put(_ context.Context, k string, v []byte) error { b[k] = v; return nil }
func (b blobs) Get(_ context.Context, k string) ([]byte, error) {
	v, ok := b[k]
	if !ok {
		return nil, errors.New("missing")
	}
	return v, nil
}
func (b blobs) Delete(_ context.Context, k string) error { delete(b, k); return nil }

type scanner struct{ err error }

func (s scanner) Check(context.Context, []byte) error { return s.err }

type rig struct {
	t                   *testing.T
	api                 http.Handler
	svc                 *application.Service
	mail                *mailbox
	tg                  *channel
	workerDB, scannerDB *pgxpool.Pool
}

func (x rig) worker() *application.Service {
	return &application.Service{DB: x.workerDB, Key: x.svc.Key, Telegram: x.svc.Telegram, Blobs: x.svc.Blobs, Events: x.svc.Events}
}

func (x rig) scanner() *application.Service {
	return &application.Service{DB: x.scannerDB, Blobs: x.svc.Blobs}
}

func (x rig) call(method, path, token string, input any, key string, want int) application.M {
	x.t.Helper()
	data, _ := json.Marshal(input)
	if input == nil {
		data = nil
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	x.api.ServeHTTP(w, req)
	if w.Code != want {
		x.t.Fatalf("%s %s got %d want %d, response %s", method, path, w.Code, want, w.Body.String())
	}
	var result application.M
	if json.Unmarshal(w.Body.Bytes(), &result) != nil {
		x.t.Fatal("invalid JSON")
	}
	return result
}
func (x rig) signup(email, password string) (string, string) {
	x.t.Helper()
	x.call("POST", "/v1/accounts", "", application.M{"email": email, "password": password}, "", 202)
	x.call("POST", "/v1/accounts/verify", "", application.M{"proof": x.mail.last, "password": password}, "", 200)
	out := x.call("POST", "/v1/auth/login", "", application.M{"email": email, "password": password}, "", 200)
	return out["challenge"].(string), email
}
func (x rig) mfa(challenge string) (application.M, string) {
	x.t.Helper()
	out := x.call("POST", "/v1/auth/totp/enroll", challenge, nil, "", 200)
	u, e := url.Parse(out["provisioning_uri"].(string))
	if e != nil {
		x.t.Fatal(e)
	}
	seed := u.Query().Get("secret")
	code, _ := totp.GenerateCode(seed, time.Now().Add(-30*time.Second))
	return x.call("POST", "/v1/auth/totp/verify", challenge, application.M{"code": code}, "", 200), seed
}
func TestPostgreSQLPlatform(t *testing.T) {
	x := acceptanceRig(t)
	ctx := context.Background()
	db, mail, tg, svc := x.svc.DB, x.mail, x.tg, x.svc
	var e error
	pwd := security.Token()
	// A second registration for an unverified address is bound to the
	// password chosen in that registration, including after a prior attempt.
	preclaimed := security.Token() + "@example.invalid"
	x.call("POST", "/v1/accounts", "", application.M{"email": preclaimed, "password": security.Token()}, "", 202)
	staleProof := mail.last
	x.call("POST", "/v1/accounts", "", application.M{"email": preclaimed, "password": pwd}, "", 202)
	x.call("POST", "/v1/accounts/verify", "", application.M{"proof": staleProof, "password": pwd}, "", 401)
	x.call("POST", "/v1/accounts/verify", "", application.M{"proof": mail.last, "password": pwd}, "", 200)
	a, _ := x.signup(security.Token()+"@example.invalid", pwd)
	session, _ := x.mfa(a)
	owner := session["access_token"].(string)
	p := x.call("POST", "/v1/projects", owner, application.M{"name": "demo"}, "", 201)["id"].(string)
	prefix := "/v1/projects/" + p
	b, email := x.signup(security.Token()+"@example.invalid", pwd)
	x.call("GET", prefix, b, nil, "", 401)
	x.call("POST", prefix+"/invitations", owner, application.M{"email": email, "role": "owner"}, "", 400)
	x.call("POST", prefix+"/invitations", owner, application.M{"email": email, "role": "operator"}, "", 201)
	proof := strings.Fields(mail.last)[1]
	temp := x.call("POST", prefix+"/invitations/redeem", b, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	x.call("POST", prefix+"/invitations/redeem", b, application.M{"proof": proof}, "", 404)
	activation, seed := x.mfa(temp)
	newPass := security.Token()
	x.call("POST", "/v1/auth/password", activation["challenge"].(string), application.M{"password": pwd, "new_password": newPass}, "", 200)
	challenge := x.call("POST", "/v1/auth/login", "", application.M{"email": email, "password": newPass}, "", 200)["challenge"].(string)
	code, _ := totp.GenerateCode(seed, time.Now())
	member := x.call("POST", "/v1/auth/totp/verify", challenge, application.M{"code": code}, "", 200)["access_token"].(string)
	memberID := x.call("GET", "/v1/accounts/me", member, nil, "", 200)["id"].(string)
	x.call("GET", prefix, member, nil, "", 200)
	p2 := x.call("POST", "/v1/projects", owner, application.M{"name": "other"}, "", 201)["id"].(string)
	x.call("GET", "/v1/projects/"+p2, member, nil, "", 404)
	var count int
	if e = db.QueryRow(ctx, "SELECT count(*) FROM projects").Scan(&count); e != nil || count != 0 {
		t.Fatal("RLS without context", count, e)
	}
	tx, e := db.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = application.Scope(ctx, tx, p); e != nil {
		t.Fatal(e)
	}
	if e = tx.QueryRow(ctx, "SELECT count(*) FROM projects WHERE id=$1", p2).Scan(&count); e != nil || count != 0 {
		t.Fatal("RLS cross-project", count, e)
	}
	tx.Rollback(ctx)
	input := application.M{"text": "local note"}
	t1 := x.call("POST", prefix+"/conversations", owner, input, "command-demo", 201)
	t2 := x.call("POST", prefix+"/conversations", owner, input, "command-demo", 201)
	if t1["id"] != t2["id"] {
		t.Fatal("idempotency")
	}
	x.call("POST", prefix+"/conversations", owner, application.M{"text": "different"}, "command-demo", 409)
	channelID := x.call("POST", prefix+"/integrations/telegram", owner, application.M{"token": security.Token()}, "", 201)["integration_ref"].(string)
	incoming := application.Incoming{Event: 11, Address: "synthetic-address", Text: "inbound"}
	if e = svc.Ingest(ctx, p, channelID, "invalid", incoming); e == nil {
		t.Fatal("forged webhook accepted")
	}
	for range 2 {
		if e = svc.Ingest(ctx, p, channelID, tg.proof, incoming); e != nil {
			t.Fatal(e)
		}
	}
	items := x.call("GET", prefix+"/conversations", member, nil, "", 200)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 tickets, got %d", len(items))
	}
	var ref string
	for _, it := range items {
		v := it.(map[string]any)["id"].(string)
		if v != t1["id"] {
			ref = v
		}
	}
	ticket := prefix + "/conversations/" + ref
	x.call("POST", ticket+"/claim", member, application.M{"expected_version": 1}, "", 200)
	x.call("POST", ticket+"/transitions", member, application.M{"expected_version": 2, "state": "working"}, "", 200)
	x.call("POST", ticket+"/messages", member, application.M{"kind": "reply", "text": "ответ"}, "send-demo", 201)
	for range 2 {
		if e = x.worker().Work(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	if tg.sends != 1 {
		t.Fatal("ambiguous delivery replay")
	}
	history := x.call("GET", ticket+"/messages", member, nil, "", 200)
	if len(history["items"].([]any)) != 2 {
		t.Fatal("invalid timeline")
	}
	serialized, _ := json.Marshal(history)
	if bytes.Contains(serialized, []byte(incoming.Address)) {
		t.Fatal("identity leak")
	}
	f := x.call("POST", prefix+"/attachments", member, application.M{"ticket_ref": ref}, "", 201)["attachment_ref"].(string)
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil)
	_, e = svc.Run(ctx, application.Request{Project: p, Op: "uploadFile", ID: f, Bearer: member, Data: buf.Bytes(), Mime: "image/jpeg", Extension: ".jpg"})
	if e != nil {
		t.Fatal(e)
	}
	x.call("GET", prefix+"/attachments/"+f+"/content", member, nil, "", 404)
	if x.scanner().Scan(ctx, p, scanner{errors.New("offline")}) == nil {
		t.Fatal("scanner outage ignored")
	}
	x.call("GET", prefix+"/attachments/"+f+"/content", member, nil, "", 404)
	if e = x.scanner().Scan(ctx, p, scanner{}); e != nil {
		t.Fatal(e)
	}
	if got := x.call("GET", prefix+"/attachments/"+f, member, nil, "", 200)["state"]; got != "quarantine" {
		t.Fatal("scanner must not publish the file")
	}
	if e = x.worker().PublishScanned(ctx, p); e != nil {
		t.Fatal(e)
	}
	if status := x.call("GET", prefix+"/attachments/"+f, member, nil, "", 200)["state"]; status != "ready" {
		t.Fatal(status)
	}
	x.call("DELETE", prefix+"/attachments/"+f, member, nil, "", 200)
	x.call("GET", prefix+"/attachments/"+f+"/content", member, nil, "", 404)
	if e = x.worker().Maintenance(ctx, p); e != nil {
		t.Fatal(e)
	}
	if len(svc.Blobs.(blobs)) != 0 {
		t.Fatal("object cleanup did not remove the original and the derivative")
	}
	diagnostics := x.call("GET", prefix+"/diagnostics", owner, nil, "", 200)
	if diagnostics["delivery_unknown"] != float64(1) || diagnostics["file_cleanup_pending"] != float64(0) {
		t.Fatal("unexpected project diagnostics")
	}
	x.call("GET", prefix+"/diagnostics", member, nil, "", 403)
	x.policyChecks(prefix, owner, member, ref)
	x.call("POST", prefix+"/roles/operator/publish", owner, application.M{"expected_version": 0, "permissions": []string{"tickets.read", "tickets.claim", "messages.read", "files.read"}}, "", 200)
	x.call("POST", ticket+"/messages", member, application.M{"kind": "note", "text": "forbidden"}, "blocked-note", 403)
	x.call("POST", prefix+"/roles/operator/publish", owner, application.M{"expected_version": 1, "permissions": []string{"owner"}}, "", 400)
	// Архивная версия диалога продолжает допускать переход, разрешённый при открытии.
	_, e = svc.Run(ctx, application.Request{Project: p, Op: "refresh", Bearer: owner})
	if e == nil {
		t.Fatal("access token used as refresh token")
	}
	offer := x.call("POST", prefix+"/ownership-transfers", owner, application.M{"expected_version": 1, "membership": memberID}, "", 201)["transfer_ref"].(string)
	incomingOffers := x.call("GET", prefix+"/ownership-transfers", member, nil, "", 200)["items"].([]any)
	if len(incomingOffers) != 1 || incomingOffers[0].(map[string]any)["transfer_ref"] != offer {
		t.Fatal("recipient cannot locate the ownership offer")
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Run(ctx, application.Request{Op: "accept", Project: p, ID: offer, Bearer: member, Input: application.Input{Version: 1}})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("ownership wins %d", wins)
	}
	x.call("GET", prefix, owner, nil, "", 404)
	refresh := session["refresh_token"].(string)
	rotated := x.call("POST", "/v1/auth/refresh", refresh, nil, "", 200)
	x.call("POST", "/v1/auth/refresh", refresh, nil, "", 401)
	x.call("GET", "/v1/accounts/me", rotated["access_token"].(string), nil, "", 401)
	if role := x.call("GET", prefix, member, nil, "", 200)["role"]; role != "owner" {
		t.Fatal(role)
	}
}
