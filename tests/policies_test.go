package tests

import (
	"context"
	"encoding/json"
	"strings"

	"supportplatform/internal/application"
)

type events struct{ sent []byte }

func (h *events) Allowed(u string) bool { return u == "https://example.invalid/events" }
func (h *events) Deliver(_ context.Context, _, _, _ string, payload []byte) error {
	h.sent = payload
	return nil
}
func (x rig) policyChecks(prefix, owner, member, ref string) {
	x.t.Helper()
	ctx := context.Background()
	p := strings.TrimPrefix(prefix, "/v1/projects/")
	mk := func(path string, data application.M) application.M {
		return x.call("POST", prefix+path, owner, data, "", 200)
	}
	draft := x.call("POST", prefix+"/config/versions", owner, application.M{"expected_version": 1, "preset": "custom", "sla_minutes": 10, "notify_due": true}, "", 201)["draft_ref"].(string)
	mk("/config/versions/"+draft+"/publish", application.M{"expected_version": 1})
	x.call("POST", prefix+"/config/versions/"+draft+"/publish", owner, application.M{"expected_version": 1}, "", 409)
	graph := map[string][]string{"created": {"closed"}, "assigned": {"working", "closed"}, "working": {"closed"}, "paused": {"closed"}}
	mk("/workflows/publish", application.M{"expected_version": 0, "edges": graph})
	mk("/automations/assignment", application.M{"expected_version": 1, "assignment": "least_loaded"})
	rule := x.call("POST", prefix+"/automations", owner,
		application.M{"trigger": "ticket.transition", "state": "closed", "enabled": true}, "", 201)["id"].(string)
	x.call("POST", prefix+"/automations/"+rule+"/publish", owner,
		application.M{"trigger": "ticket.transition", "state": "closed", "enabled": true, "expected_version": 0}, "", 409)
	ticket := x.call("POST", prefix+"/conversations", owner, application.M{"text": "private body"}, "policy-ticket", 201)
	if ticket["state"] != "assigned" {
		x.t.Fatal("automatic assignment")
	}
	path := prefix + "/conversations/" + ticket["id"].(string)
	x.call("POST", path+"/transitions", member, application.M{"expected_version": 1, "state": "working"}, "", 200)
	x.call("POST", path+"/transitions", member, application.M{"expected_version": 2, "state": "paused"}, "", 409)
	eventBus := &events{}
	x.svc.Events = eventBus
	hook := x.call("POST", prefix+"/webhooks", owner, application.M{"destination": "https://example.invalid/events"}, "", 201)
	x.call("POST", path+"/transitions", member, application.M{"expected_version": 2, "state": "closed"}, "", 200)
	notifications := x.call("GET", prefix+"/notifications", member, nil, "", 200)["items"].([]any)
	if len(notifications) != 1 || notifications[0].(map[string]any)["kind"] != "automation:"+rule {
		x.t.Fatal("expected a scoped automation notification")
	}
	export := x.call("POST", prefix+"/exports", member, application.M{"ticket_ref": ref}, "", 202)["job_ref"].(string)
	if e := x.worker().Maintenance(ctx, p); e != nil {
		x.t.Fatal(e)
	}
	out := x.call("GET", prefix+"/exports/"+export, member, nil, "", 200)
	if out["status"] != "ready" {
		x.t.Fatal(out["status"])
	}
	if len(eventBus.sent) == 0 || strings.Contains(string(eventBus.sent), "private body") {
		x.t.Fatal("projection of webhook")
	}
	var event application.M
	if json.Unmarshal(eventBus.sent, &event) != nil || event["event_id"] == nil {
		x.t.Fatal("event envelope")
	}
	x.call("POST", prefix+"/webhooks/"+hook["subscription_ref"].(string)+"/revoke", owner, nil, "", 200)
	x.call("PUT", prefix+"/settings/retention", owner, application.M{"file_days": 5, "message_days": 10, "expected_version": 2}, "", 200)
	x.call("POST", prefix+"/webhooks", member, application.M{"destination": "https://example.invalid/events"}, "", 403)
}
