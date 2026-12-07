package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"supportplatform/internal/application"
	"supportplatform/internal/security"
	"supportplatform/internal/transport"
)

func TestTicketMetadataAPI(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Metadata")
	other := x.newProject(owner, "Metadata isolation")
	base := "/v1/projects/" + project + "/conversations"
	created := x.call("POST", base, owner, application.M{"text": "synthetic note", "subject": "Synthetic topic", "priority": "low"}, "metadata-01", 201)
	ref := created["id"].(string)
	path := base + "/" + ref
	detail := x.call("GET", path, owner, nil, "", 200)
	if detail["subject"] != "Synthetic topic" || detail["priority"] != "low" || detail["assignee_ref"] != nil || detail["last_message_at"] == nil {
		t.Fatal("invalid conversation metadata")
	}
	x.call("PATCH", path, owner, application.M{"priority": "high", "expected_version": 1}, "", 403)
	x.call("POST", path+"/claim", owner, application.M{"expected_version": 1}, "", 200)
	x.call("PATCH", path, owner, application.M{"subject": "Updated topic", "priority": "urgent", "expected_version": 2}, "", 200)
	x.call("PATCH", path, owner, application.M{"priority": "low", "expected_version": 2}, "", 409)
	x.call("PATCH", path, owner, application.M{"subject": strings.Repeat("x", 161), "expected_version": 3}, "", 400)
	x.call("PATCH", "/v1/projects/"+other+"/conversations/"+ref, owner, application.M{"priority": "low", "expected_version": 3}, "", 404)
	updated := x.call("GET", path, owner, nil, "", 200)
	start, startErr := time.Parse(time.RFC3339Nano, detail["updated_at"].(string))
	end, endErr := time.Parse(time.RFC3339Nano, updated["updated_at"].(string))
	if startErr != nil || endErr != nil || !end.After(start) || updated["created_at"] != detail["created_at"] || updated["last_message_at"] != detail["last_message_at"] {
		t.Fatal("editing must advance only the modification timestamp")
	}
	assignee := updated["assignee_ref"].(string)
	rows := x.call("GET", base+"?priority=urgent&sort=priority&assignee="+assignee+"&q=Updated", owner, nil, "", 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["id"] != ref {
		t.Fatal("filtered list omitted the assigned conversation")
	}
	rows = x.call("GET", base+"?assignee=unassigned", owner, nil, "", 200)["items"].([]any)
	if len(rows) != 0 {
		t.Fatal("assigned conversation appeared in the unassigned filter")
	}
	x.call("GET", base+"?sort=priority&cursor=invalid", owner, nil, "", 400)
	x.call("GET", base+"?priority=unknown", owner, nil, "", 400)
	tx, err := x.svc.DB.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if err = application.Scope(t.Context(), tx, project); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(t.Context(), `INSERT INTO tickets(project_id,config_version,due_at,priority)
		SELECT $1,1,now()+interval '1 hour',CASE WHEN item<28 THEN 'high' ELSE 'low' END
		FROM generate_series(1,55) item`, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	first := x.call("GET", base+"?sort=priority", owner, nil, "", 200)
	next := x.call("GET", base+"?sort=priority&cursor="+first["next_cursor"].(string), owner, nil, "", 200)
	firstRows, nextRows := first["items"].([]any), next["items"].([]any)
	if len(firstRows) != 50 || len(nextRows) != 6 || next["next_cursor"] != nil || firstRows[0].(map[string]any)["id"] != ref {
		t.Fatal("priority cursor did not preserve the page boundaries or order")
	}
	seen := map[any]bool{}
	for _, row := range append(firstRows, nextRows...) {
		ref := row.(map[string]any)["id"]
		if seen[ref] {
			t.Fatal("duplicate conversation across priority pages")
		}
		seen[ref] = true
	}
}

type testEventSender struct {
	destinations map[string]bool
	events       []string
	proofs       []string
	fail         bool
}

func (s *testEventSender) Allowed(destination string) bool { return s.destinations[destination] }
func (s *testEventSender) Deliver(_ context.Context, destination, id, proof string, body []byte) error {
	var payload application.M
	if !s.Allowed(destination) || json.Unmarshal(body, &payload) != nil || payload["event_id"] != id || len(payload) != 4 {
		return errors.New("invalid event")
	}
	s.events = append(s.events, id)
	s.proofs = append(s.proofs, proof)
	if s.fail {
		return errors.New("temporary test failure")
	}
	return nil
}

func TestWebhookManagementAndDelivery(t *testing.T) {
	x := acceptanceRig(t)
	const oldURL = "https://events.example.invalid/receive"
	const nextURL = "https://events.example.invalid/new"
	sender := &testEventSender{destinations: map[string]bool{oldURL: true, nextURL: true}}
	x.svc.Events = sender
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Webhooks")
	other := x.newProject(owner, "Webhook isolation")
	base := "/v1/projects/" + project
	hooks := base + "/webhooks"
	operator, _ := x.addOperator(project, owner)
	created := x.call("POST", hooks, owner, application.M{"destination": oldURL}, "", 201)
	ref := created["subscription_ref"].(string)
	path := hooks + "/" + ref
	x.call("GET", hooks, operator, nil, "", 403)
	x.call("GET", "/v1/projects/"+other+"/webhooks/"+ref, owner, nil, "", 404)
	x.call("PATCH", path, operator, application.M{"destination": oldURL, "enabled": true, "expected_version": 1}, "", 403)
	detail := x.call("GET", path, owner, nil, "", 200)
	if detail["destination"] != oldURL || detail["signing_secret"] != nil {
		t.Fatal("unexpected subscription projection")
	}
	m := x.call("GET", hooks, owner, nil, "", 200)["items"].([]any)[0].(map[string]any)
	if m["id"] != ref || m["signing_secret"] != nil {
		t.Fatal("invalid list projection")
	}
	x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic event"}, "hook-event-01", 201)
	x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic event"}, "hook-event-01", 201)
	sender.fail = true
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	delivery := x.call("GET", path+"/deliveries", owner, nil, "", 200)["items"].([]any)
	if len(delivery) != 1 || delivery[0].(map[string]any)["attempt"] != float64(1) {
		t.Fatal("event was queued more than once or attempt was not recorded")
	}
	event := delivery[0].(map[string]any)["event_id"].(string)
	x.scopedFixture(project, "UPDATE hook_jobs SET available=now() WHERE project_id=$1 AND event_id=$2", project, event)
	sender.fail = false
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	if len(sender.events) != 2 || sender.events[0] != sender.events[1] {
		t.Fatal("retry must retain the signed event identifier")
	}

	x.call("POST", base+"/conversations", owner, application.M{"text": "another synthetic event"}, "hook-event-02", 201)
	changed := x.call("PATCH", path, owner, application.M{"destination": nextURL, "enabled": false, "expected_version": 1}, "", 200)
	if changed["active"] != false || changed["signing_secret"] == created["signing_secret"] || changed["signing_secret"] == nil {
		t.Fatal("moving a subscription must rotate its signing secret")
	}
	x.call("PATCH", path, owner, application.M{"destination": nextURL, "enabled": true, "expected_version": 1}, "", 409)
	rotated := x.call("POST", path+"/rotate", owner, application.M{"expected_version": 2}, "", 200)
	if rotated["signing_secret"] == nil || rotated["signing_secret"] == changed["signing_secret"] {
		t.Fatal("rotation did not issue a new signing secret")
	}
	x.call("PATCH", path, owner, application.M{"destination": nextURL, "enabled": true, "expected_version": 3}, "", 200)
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	if len(sender.events) != 2 {
		t.Fatal("moving the destination did not cancel its previous queue")
	}
	x.call("POST", base+"/conversations", owner, application.M{"text": "rotated synthetic event"}, "hook-event-03", 201)
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	if len(sender.events) != 3 || sender.proofs[2] != rotated["signing_secret"] {
		t.Fatal("worker did not use the freshly rotated signing secret")
	}
	x.call("POST", path+"/revoke", owner, nil, "", 200)
	x.call("PATCH", path, owner, application.M{"destination": nextURL, "enabled": true, "expected_version": 5}, "", 409)
}

type mailUnavailable struct{}

func (mailUnavailable) Send(context.Context, string, string, string) error {
	return errors.New("synthetic SMTP outage")
}

type confirmedChannel struct{ *channel }

func (confirmedChannel) Send(context.Context, string, string, string) (string, error) {
	return "delivered", nil
}

func TestPublicAuthResponseWhenMailUnavailable(t *testing.T) {
	x := acceptanceRig(t)
	_, registered := x.newAccount()
	x.svc.Mail = mailUnavailable{}
	for _, email := range []string{registered, "new-outage@example.invalid"} {
		x.call("POST", "/v1/auth/password/reset", "", application.M{"email": email}, "", 202)
		x.call("POST", "/v1/accounts", "", application.M{"email": email, "password": "Synthetic mail test password"}, "", 202)
	}
}

func TestQueuedExportRechecksCurrentCapability(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Worker authorization")
	base := "/v1/projects/" + project
	operator, _ := x.addOperator(project, owner)
	conversation := x.call("POST", base+"/conversations", operator, application.M{"text": "synthetic note"}, "export-auth-01", 201)["id"].(string)
	x.call("POST", base+"/conversations/"+conversation+"/claim", operator, application.M{"expected_version": 1}, "", 200)
	job := x.call("POST", base+"/exports", operator, application.M{"ticket_ref": conversation}, "", 202)["job_ref"].(string)
	path := base + "/roles/operator/publish"
	x.call("POST", path, owner, application.M{"permissions": []string{"tickets.read"}, "expected_version": 0}, "", 200)
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	x.call("GET", base+"/exports/"+job, operator, nil, "", 403)
	x.call("POST", path, owner, application.M{"permissions": []string{"tickets.read", "exports.create"}, "expected_version": 1}, "", 200)
	if result := x.call("GET", base+"/exports/"+job, operator, nil, "", 200); result["status"] != "failed" {
		t.Fatal("worker prepared an export after the actor's export capability was withdrawn")
	}
}

func TestHistoricalAnalyticsTenantScope(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Analytics")
	other := x.newProject(owner, "Analytics isolation")
	base := "/v1/projects/" + project
	operator, _ := x.addOperator(project, owner)
	old := x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic closed"}, "analytics-old", 201)["id"].(string)
	x.call("POST", base+"/conversations/"+old+"/claim", owner, application.M{"expected_version": 1}, "", 200)
	x.call("POST", base+"/conversations/"+old+"/transitions", owner, application.M{"state": "closed", "expected_version": 2}, "", 200)
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1)
	tomorrow := today.AddDate(0, 0, 1)
	x.scopedFixture(project, "UPDATE tickets SET created_at=$3,closed_at=$4,due_at=$5 WHERE project_id=$1 AND id=$2", project, old, yesterday.Add(time.Hour), yesterday.Add(2*time.Hour), yesterday.Add(4*time.Hour))
	x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic open", "subject": "Public report fixture"}, "analytics-today", 201)
	x.call("POST", "/v1/projects/"+other+"/conversations", owner, application.M{"text": "other tenant"}, "analytics-other", 201)
	period := "from=" + today.Format("2006-01-02") + "&to=" + tomorrow.Format("2006-01-02")
	report := x.call("GET", base+"/analytics?"+period+"&timezone=UTC&bucket=day", owner, nil, "", 200)
	current := report["current"].(map[string]any)
	previous := report["previous"].(map[string]any)
	if current["received"] != float64(1) || current["open_end"] != float64(1) || current["resolved"] != float64(0) ||
		previous["received"] != float64(1) || previous["resolved"] != float64(1) || previous["sla_met"] != float64(1) ||
		previous["avg_resolution_seconds"] != float64(3600) || previous["statuses"] != nil {
		t.Fatal("historical comparison did not use ticket lifetime and snapshot coverage")
	}
	if len(current["buckets"].([]any)) != 1 || len(current["statuses"].([]any)) != 2 {
		t.Fatal("one-day report did not include both historical states")
	}
	limited := x.call("GET", base+"/analytics?"+period+"&timezone=UTC&bucket=week", operator, nil, "", 200)
	if limited["previous"].(map[string]any)["resolved"] != float64(0) {
		t.Fatal("operator's analytics included another assignee's tickets")
	}
	x.call("GET", "/v1/projects/"+other+"/analytics?"+period+"&timezone=UTC&bucket=day", operator, nil, "", 404)
	x.call("GET", base+"/analytics?"+period+"&timezone=invalid-zone&bucket=day", owner, nil, "", 400)

	x.svc.Telegram = confirmedChannel{x.tg}
	channel := x.call("POST", base+"/integrations/telegram", owner, application.M{"token": security.Token()}, "", 201)["integration_ref"].(string)
	if err := x.worker().Provision(t.Context(), project, channel); err != nil {
		t.Fatal(err)
	}
	if err := x.svc.Ingest(t.Context(), project, channel, x.tg.proof, application.Incoming{Event: 1, Address: "synthetic-address", Text: "Private report fixture"}); err != nil {
		t.Fatal(err)
	}
	rows := x.call("GET", base+"/conversations", operator, nil, "", 200)["items"].([]any)
	for _, row := range rows {
		candidate := row.(map[string]any)
		if candidate["last_customer_message_at"] != nil {
			path := base + "/conversations/" + candidate["id"].(string)
			x.call("POST", path+"/claim", operator, application.M{"expected_version": 1}, "", 200)
			x.call("POST", path+"/transitions", operator, application.M{"state": "working", "expected_version": 2}, "", 200)
			x.call("POST", path+"/messages", operator, application.M{"text": "Synthetic confirmed reply", "kind": "reply"}, "analytics-reply-01", 201)
		}
	}
	if err := x.worker().Work(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	metric := func() map[string]any {
		return x.call("GET", base+"/analytics?"+period+"&timezone=UTC&bucket=day", operator, nil, "", 200)["current"].(map[string]any)
	}
	search := func() int {
		return len(x.call("GET", base+"/conversations?q=Private%20report", operator, nil, "", 200)["items"].([]any))
	}
	result := metric()
	seconds, ok := result["avg_first_reply_seconds"].(float64)
	if result["first_reply_samples"] != float64(1) || !ok || seconds < 0 || search() != 1 {
		t.Fatal("authorized staff did not see the recorded confirmed reply or available search result")
	}
	x.call("POST", base+"/roles/operator/publish", owner, application.M{"permissions": []string{"tickets.read"}, "expected_version": 0}, "", 200)
	result = metric()
	if result["first_reply_samples"] != float64(0) || result["avg_first_reply_seconds"] != nil || search() != 0 ||
		result["received"] != float64(2) {
		t.Fatal("revoking messages.read must suppress message-derived metrics and search while preserving the visible queue")
	}
	if rows := x.call("GET", base+"/conversations?q=Public%20report", operator, nil, "", 200)["items"].([]any); len(rows) != 1 {
		t.Fatal("revoking messages.read should preserve search by the visible subject")
	}
}

func TestTenantContextClearedAfterRollback(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Pool scope A")
	other := x.newProject(owner, "Pool scope B")
	ticket := x.call("POST", "/v1/projects/"+project+"/conversations", owner, application.M{"text": "scope test"}, "pool-scope-01", 201)["id"].(string)
	conn, err := x.svc.DB.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if err = application.Scope(t.Context(), tx, project); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err = tx.QueryRow(t.Context(), "SELECT count(*) FROM ticket_state_history WHERE project_id=$1", project).Scan(&rows); err != nil || rows != 1 {
		t.Fatal("tenant scope did not read its own historical row", err)
	}
	if err = tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = conn.QueryRow(t.Context(), "SELECT count(*) FROM ticket_state_history").Scan(&rows); err != nil || rows != 0 {
		t.Fatal("historical rows visible after rollback on the same connection", err)
	}
	next, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer next.Rollback(t.Context())
	if err = application.Scope(t.Context(), next, other); err != nil {
		t.Fatal(err)
	}
	if err = next.QueryRow(t.Context(), "SELECT count(*) FROM ticket_state_history WHERE project_id=$1", project).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("historical rows visible from an unrelated project", err)
	}
	_, err = next.Exec(t.Context(), "INSERT INTO ticket_state_history(project_id,ticket,at,state) VALUES($1,$2,now(),'created')", project, ticket)
	var fault *pgconn.PgError
	if !errors.As(err, &fault) || fault.Code != "42501" {
		t.Fatal("expected scoped write rejection", err)
	}
}

func TestIngressRateLimitsArePerClient(t *testing.T) {
	x := acceptanceRig(t)
	const first, second = "192.0.2.21", "192.0.2.22"
	_, err := x.svc.DB.Exec(t.Context(), `INSERT INTO limits(bucket,n,until_at) VALUES($1,240,now()+interval '1 minute')`,
		security.Lookup(x.svc.Key, "ip:"+first))
	if err != nil {
		t.Fatal(err)
	}
	handler := (transport.API{App: x.svc, TrustLoopbackClientIP: true}).Handler()
	for _, sample := range []struct {
		address string
		status  int
	}{{first, http.StatusTooManyRequests}, {second, http.StatusOK}, {"", http.StatusBadRequest}} {
		req := httptest.NewRequest("GET", "/openapi.json", nil)
		req.RemoteAddr = "127.0.0.1:8080"
		if sample.address != "" {
			req.Header.Set("X-Real-IP", sample.address)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != sample.status {
			t.Fatalf("unexpected ingress status: got %d want %d", response.Code, sample.status)
		}
	}
}
