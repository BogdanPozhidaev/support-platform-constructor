package tests

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"supportplatform/internal/application"
	"supportplatform/internal/security"
)

func TestProcessPrivileges(t *testing.T) {
	x := acceptanceRig(t)
	if revoked := os.Getenv("SUPPORT_TEST_REVOKED_PROBE"); revoked != "" {
		x.call("GET", "/v1/accounts/me", revoked, nil, "", 401)
	}
	for _, test := range []struct {
		db    *pgxpool.Pool
		query string
		want  bool
	}{
		{x.svc.DB, "SELECT has_schema_privilege('support','CREATE')", false},
		{x.svc.DB, "SELECT has_table_privilege('dispatch_projects','SELECT')", false},
		{x.svc.DB, "SELECT has_column_privilege('attachments','scan_digest','UPDATE')", false},
		{x.workerDB, "SELECT has_column_privilege('accounts','password_hash','SELECT')", false},
		{x.workerDB, "SELECT has_table_privilege('sessions','DELETE')", false},
		{x.workerDB, "SELECT has_column_privilege('projects','owner','UPDATE')", false},
		{x.workerDB, "SELECT has_table_privilege('dispatch_projects','SELECT')", true},
		{x.scannerDB, "SELECT has_table_privilege('tickets','UPDATE')", false},
		{x.scannerDB, "SELECT has_table_privilege('sessions','SELECT')", false},
		{x.scannerDB, "SELECT has_column_privilege('accounts','seed','SELECT')", false},
		{x.scannerDB, "SELECT has_column_privilege('attachments','state','UPDATE')", false},
		{x.scannerDB, "SELECT has_column_privilege('attachments','scan_digest','UPDATE')", true},
		{x.scannerDB, "SELECT has_column_privilege('channels','token','SELECT')", false},
	} {
		var got bool
		if err := test.db.QueryRow(t.Context(), test.query).Scan(&got); err != nil || got != test.want {
			t.Fatalf("unexpected privilege for %s: %v, %v", test.query, got, err)
		}
	}
	if err := application.MustRuntime(t.Context(), x.scannerDB, "api"); err == nil {
		t.Fatal("scanner credential accepted in API mode")
	}
	if err := application.MustRuntime(t.Context(), x.svc.DB, "worker"); err == nil {
		t.Fatal("API credential accepted in worker mode")
	}
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Scanner scope")
	second := x.newProject(owner, "Isolated files")
	ref := x.call("POST", "/v1/projects/"+project+"/conversations", owner, application.M{"text": "synthetic note"}, "privacy-scan-01", 201)["id"].(string)
	path := "/v1/projects/" + project
	x.call("POST", path+"/conversations/"+ref+"/claim", owner, application.M{"expected_version": 1}, "", 200)
	x.call("POST", path+"/attachments", owner, application.M{"ticket_ref": ref}, "", 201)

	connection, err := x.scannerDB.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Release()
	read := func(project string, want int) {
		t.Helper()
		tx, err := connection.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(t.Context())
		if project != "" {
			if err = application.Scope(t.Context(), tx, project); err != nil {
				t.Fatal(err)
			}
		}
		var n int
		if err = tx.QueryRow(t.Context(), "SELECT count(id) FROM attachments").Scan(&n); err != nil || n != want {
			t.Fatal("scanner selection exceeded the tenant boundary", err)
		}
	}
	read(project, 1)
	read("", 0)
	read(second, 0)
}

func TestRecoveryRevokesPriorCredentials(t *testing.T) {
	x := acceptanceRig(t)
	password := security.Token()
	challenge, email := x.signup(security.Token()+"@example.invalid", password)
	session, _ := x.mfa(challenge)
	old := session["access_token"].(string)
	code := session["recovery_codes"].([]any)[0].(string)
	challenge = x.loginChallenge(email, password)
	recovered := x.call("POST", "/v1/auth/totp/recover", challenge, application.M{"code": code}, "", 200)
	pending := recovered["challenge"].(string)
	x.call("GET", "/v1/accounts/me", old, nil, "", 401)
	x.call("GET", "/v1/accounts/me", pending, nil, "", 401)
	challenge = x.loginChallenge(email, password)
	x.call("POST", "/v1/auth/totp/recover", challenge, application.M{"code": code}, "", 401)
	replacement, _ := x.mfa(pending)
	x.call("GET", "/v1/accounts/me", replacement["access_token"].(string), nil, "", 200)
	x.call("GET", "/v1/accounts/me", old, nil, "", 401)
}
