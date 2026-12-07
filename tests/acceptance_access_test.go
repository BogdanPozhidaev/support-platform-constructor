package tests

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"supportplatform/internal/application"
	"supportplatform/internal/security"
	"supportplatform/internal/transport"
)

func acceptanceRig(t *testing.T) rig {
	t.Helper()
	dsn := os.Getenv("SUPPORT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL runtime DSN")
	}
	db := runtimePool(t, dsn, "api")
	worker := runtimePool(t, os.Getenv("SUPPORT_TEST_WORKER_DSN"), "worker")
	scan := runtimePool(t, os.Getenv("SUPPORT_TEST_SCANNER_DSN"), "scanner")
	key := security.Digest(security.Token())
	mail := &mailbox{}
	bot := &channel{}
	service := &application.Service{DB: db, Key: key, Mail: mail, Telegram: bot, Blobs: blobs{}}
	return rig{t: t, api: transport.API{App: service}.Handler(), svc: service, mail: mail, tg: bot, workerDB: worker, scannerDB: scan}
}

func runtimePool(t *testing.T, dsn, mode string) *pgxpool.Pool {
	t.Helper()
	if dsn == "" {
		t.Fatal("missing test DSN for " + mode)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test DSN")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "support,pg_catalog"
	db, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal("cannot create test pool")
	}
	t.Cleanup(db.Close)
	if err = application.MustRuntime(t.Context(), db, mode); err != nil {
		t.Fatal(err)
	}
	return db
}

func (x rig) newAccount() (access, email string) {
	x.t.Helper()
	challenge, email := x.signup(security.Token()+"@example.invalid", security.Token())
	session, _ := x.mfa(challenge)
	return session["access_token"].(string), email
}

func (x rig) newProject(access, name string) string {
	x.t.Helper()
	return x.call("POST", "/v1/projects", access, application.M{"name": name}, "", 201)["id"].(string)
}

func (x rig) inviteMember(project, owner, email, role string) (id, proof string) {
	x.t.Helper()
	result := x.call("POST", "/v1/projects/"+project+"/invitations", owner, application.M{"email": email, "role": role}, "", 201)
	return result["id"].(string), strings.Fields(x.mail.last)[1]
}

func (x rig) loginChallenge(email, pass string) string {
	x.t.Helper()
	return x.call("POST", "/v1/auth/login", "", application.M{"email": email, "password": pass}, "", 200)["challenge"].(string)
}

func (x rig) verifyFactor(challenge, seed string, offset time.Duration) application.M {
	x.t.Helper()
	code, err := totp.GenerateCode(seed, time.Now().Add(offset))
	if err != nil {
		x.t.Fatal("cannot generate synthetic TOTP")
	}
	return x.call("POST", "/v1/auth/totp/verify", challenge, application.M{"code": code}, "", 200)
}

func (x rig) scopedFixture(project string, query string, args ...any) {
	x.t.Helper()
	err := pgx.BeginFunc(x.t.Context(), x.svc.DB, func(tx pgx.Tx) error {
		if err := application.Scope(x.t.Context(), tx, project); err != nil {
			return err
		}
		tag, err := tx.Exec(x.t.Context(), query, args...)
		if err == nil && tag.RowsAffected() != 1 {
			x.t.Fatalf("fixture changed %d rows", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		x.t.Fatal(err)
	}
}

func TestAcceptanceProjectRoleMatrix(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	b := x.newProject(owner, "QA Project B")
	c := x.newProject(owner, "QA Project C")
	d := x.newProject(owner, "QA Project D")
	pwd := security.Token()
	login, email := x.signup(security.Token()+"@example.invalid", pwd)
	_, proof := x.inviteMember(b, owner, email, "moderator")
	temp := x.call("POST", "/v1/projects/"+b+"/invitations/redeem", login, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	first, seed := x.mfa(temp)
	secondPass := security.Token()
	x.call("POST", "/v1/auth/password", first["challenge"].(string), application.M{"password": pwd, "new_password": secondPass}, "", 200)
	login = x.loginChallenge(email, secondPass)
	_, proof = x.inviteMember(c, owner, email, "operator")
	temp = x.call("POST", "/v1/projects/"+c+"/invitations/redeem", login, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	second := x.verifyFactor(temp, seed, 0)
	finalPass := security.Token()
	x.call("POST", "/v1/auth/password", second["challenge"].(string), application.M{"password": secondPass, "new_password": finalPass}, "", 200)
	access := x.verifyFactor(x.loginChallenge(email, finalPass), seed, 30*time.Second)["access_token"].(string)
	a := x.newProject(access, "QA Project A")
	e := x.newProject(access, "QA Project E")
	expected := map[string]string{a: "owner", b: "moderator", c: "operator", e: "owner"}
	for id, want := range expected {
		result := x.call("GET", "/v1/projects/"+id+"/permissions", access, nil, "", 200)
		if result["role"] != want {
			t.Fatalf("effective project role: got %v, want %s", result["role"], want)
		}
	}
	items := x.call("GET", "/v1/projects", access, nil, "", 200)["items"].([]any)
	if len(items) != len(expected) {
		t.Fatalf("directory returned %d projects, want %d", len(items), len(expected))
	}
	for _, raw := range items {
		if expected[raw.(map[string]any)["id"].(string)] == "" {
			t.Fatal("directory disclosed an unrelated project")
		}
	}
	x.call("GET", "/v1/projects/"+d+"/permissions", access, nil, "", 404)
	x.call("PATCH", "/v1/projects/"+d, access, application.M{"name": "unavailable", "expected_version": 1}, "", 404)
	x.call("PATCH", "/v1/projects/"+b, access, application.M{"name": "unavailable", "expected_version": 1}, "", 403)
	x.call("GET", "/v1/projects/"+b+"/audit", access, nil, "", 403)
	x.call("POST", "/v1/projects/"+c+"/invitations", access, application.M{"email": email, "role": "operator"}, "", 403)
	x.call("POST", "/v1/projects/"+b+"/ownership-transfers", access, application.M{"membership": security.Token(), "expected_version": 1}, "", 403)
	x.call("POST", "/v1/auth/logout", access, nil, "", 200)
	x.call("GET", "/v1/projects", access, nil, "", 401)
}

func TestAcceptanceInvitationLifecycle(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "QA Invites")
	wrongProject := x.newProject(owner, "QA Other Project")
	path := "/v1/projects/" + project
	pwd := security.Token()
	challenge, email := x.signup(security.Token()+"@example.invalid", pwd)
	other, _ := x.newAccount()
	invite, proof := x.inviteMember(project, owner, email, "operator")
	x.call("POST", path+"/invitations/redeem", other, application.M{"proof": proof}, "", 404)
	x.call("POST", "/v1/projects/"+wrongProject+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 404)
	x.scopedFixture(project, "UPDATE invites SET expires=now()-interval '1 minute' WHERE id=$1", invite)
	x.call("POST", path+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 404)
	invite, proof = x.inviteMember(project, owner, email, "operator")
	x.call("POST", path+"/invitations/"+invite+"/revoke", owner, nil, "", 200)
	x.call("POST", path+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 404)
	invite, proof = x.inviteMember(project, owner, email, "operator")
	temp := x.call("POST", path+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	x.call("GET", path, temp, nil, "", 401)
	x.call("POST", path+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 404)
	x.call("POST", path+"/invitations/"+invite+"/revoke", owner, nil, "", 200)
	x.call("POST", "/v1/auth/totp/enroll", temp, nil, "", 401)
	_, proof = x.inviteMember(project, owner, email, "operator")
	temp = x.call("POST", path+"/invitations/redeem", challenge, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	activation, seed := x.mfa(temp)
	newPass := security.Token()
	x.call("POST", "/v1/auth/password", activation["challenge"].(string), application.M{"password": pwd, "new_password": newPass}, "", 200)
	x.call("POST", "/v1/auth/password", activation["challenge"].(string), application.M{"password": pwd, "new_password": newPass}, "", 401)
	access := x.verifyFactor(x.loginChallenge(email, newPass), seed, 0)["access_token"].(string)
	x.call("GET", path, access, nil, "", 200)
	if _, err := x.svc.DB.Exec(t.Context(), "UPDATE sessions SET expires=now()-interval '1 second' WHERE digest=$1", security.Digest(access)); err != nil {
		t.Fatal(err)
	}
	x.call("GET", "/v1/accounts/me", access, nil, "", 401)
}
