package tests

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/jpeg"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"supportplatform/internal/application"
	"supportplatform/internal/security"
)

func (x rig) record(method, path, access string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.2:1234"
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	x.api.ServeHTTP(w, req)
	return w
}

func (x rig) addOperator(project, owner string) (member, memberID string) {
	x.t.Helper()
	pwd := security.Token()
	login, email := x.signup(security.Token()+"@example.invalid", pwd)
	_, proof := x.inviteMember(project, owner, email, "operator")
	temp := x.call("POST", "/v1/projects/"+project+"/invitations/redeem", login, application.M{"proof": proof}, "", 200)["temporary_credential"].(string)
	act, seed := x.mfa(temp)
	next := security.Token()
	x.call("POST", "/v1/auth/password", act["challenge"].(string), application.M{"password": pwd, "new_password": next}, "", 200)
	member = x.verifyFactor(x.loginChallenge(email, next), seed, 0)["access_token"].(string)
	return member, x.call("GET", "/v1/accounts/me", member, nil, "", 200)["id"].(string)
}

func TestAcceptanceAtomicOwnership(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "QA transfer")
	path := "/v1/projects/" + project
	member, id := x.addOperator(project, owner)
	const destination = "https://events.example.invalid/ownership"
	sender := &testEventSender{destinations: map[string]bool{destination: true}}
	x.svc.Events = sender
	hook := x.call("POST", path+"/webhooks", owner, application.M{"destination": destination}, "", 201)["subscription_ref"].(string)
	x.call("POST", path+"/conversations", owner, application.M{"text": "synthetic queued event"}, "hook-owner-01", 201)
	offer := x.call("POST", path+"/ownership-transfers", owner, application.M{"membership": id, "expected_version": 1}, "", 201)["transfer_ref"].(string)
	route := path + "/ownership-transfers/" + offer + "/accept"
	x.call("POST", route, owner, application.M{"expected_version": 1}, "", 404)
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := x.record("POST", route, member, []byte(`{"expected_version":1}`), map[string]string{"Content-Type": "application/json"})
			statuses <- w.Code
		}()
	}
	wg.Wait()
	close(statuses)
	got := map[int]int{}
	for code := range statuses {
		got[code]++
	}
	if got[200] != 1 || got[409] != 1 {
		t.Fatalf("concurrent confirmation statuses: %v", got)
	}
	x.call("POST", route, member, application.M{"expected_version": 2}, "", 404)
	x.call("GET", path+"/permissions", owner, nil, "", 404)
	detail := x.call("GET", path+"/webhooks/"+hook, member, nil, "", 200)
	if detail["active"] != false || detail["revoked_at"] == nil {
		t.Fatal("ownership change did not revoke the previous Owner's subscription")
	}
	if err := x.worker().Maintenance(t.Context(), project); err != nil || len(sender.events) != 0 {
		t.Fatal("a revoked webhook remained eligible for delivery", err)
	}
	if got := x.call("GET", path+"/permissions", member, nil, "", 200)["role"]; got != "owner" {
		t.Fatal("owner transfer did not persist")
	}
	rows := x.call("GET", path+"/audit", member, nil, "", 200)["items"].([]any)
	for _, raw := range rows {
		if raw.(map[string]any)["action"] == "ownership.accept" {
			return
		}
	}
	t.Fatal("accepted ownership transfer was not audited")
}

func TestAcceptanceAnonymousConversation(t *testing.T) {
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "QA Anonymous")
	other := x.newProject(owner, "QA Second")
	base := "/v1/projects/" + project
	otherBase := "/v1/projects/" + other
	operator, operatorID := x.addOperator(project, owner)
	channel := x.call("POST", base+"/integrations/telegram", owner, application.M{"token": security.Token()}, "", 201)["integration_ref"].(string)
	const telegramID = 771001234
	const username = "synthetic_qa_username"
	const firstName = "Synthetic Private QA Name"
	const text = "Пример текста обращения"
	var logs bytes.Buffer
	logger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(logger) })
	update := func(route string, event int, proof string, want int) {
		t.Helper()
		content := text
		if event >= 24 {
			content += " " + strconv.Itoa(event)
		}
		body, err := json.Marshal(application.M{"update_id": event, "message": application.M{"text": content, "chat": application.M{"id": telegramID, "type": "private"}, "from": application.M{"id": telegramID, "username": username, "first_name": firstName}}})
		if err != nil {
			t.Fatal(err)
		}
		result := x.record("POST", route, "", body, map[string]string{"Content-Type": "application/json", "X-Telegram-Bot-Api-Secret-Token": proof})
		if result.Code != want {
			t.Fatalf("webhook returned %d, want %d", result.Code, want)
		}
	}
	ingress := "/ingress/telegram/" + project + "/" + channel
	update(ingress, 21, x.tg.proof, 200)
	update(ingress, 21, x.tg.proof, 200)
	update("/ingress/telegram/"+other+"/"+channel, 22, x.tg.proof, 403)
	queue := x.call("GET", base+"/conversations?state=created", operator, nil, "", 200)
	rows := queue["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("received %d tickets after duplicate update, want 1", len(rows))
	}
	listing := rows[0].(map[string]any)
	id := listing["id"].(string)
	alias := listing["participant_ref"].(string)
	ticket := base + "/conversations/" + id
	if details := x.call("GET", ticket, owner, nil, "", 200); details["has_thread_scope"] != false {
		t.Fatal("unassigned ticket unexpectedly exposes thread access to Owner")
	}
	x.call("GET", base+"/customers/"+alias, owner, nil, "", 404)
	x.call("GET", otherBase+"/conversations/"+id, owner, nil, "", 404)
	x.call("POST", otherBase+"/conversations/"+id+"/claim", owner, application.M{"expected_version": 1}, "", 404)
	x.call("POST", otherBase+"/conversations/"+id+"/assignment", owner, application.M{"membership": operatorID, "expected_version": 1}, "", 404)
	x.call("PATCH", otherBase, operator, application.M{"name": "inaccessible", "expected_version": 1}, "", 404)
	x.call("POST", ticket+"/assignment", owner, application.M{"membership": operatorID, "expected_version": 2}, "", 409)
	x.call("POST", ticket+"/assignment", owner, application.M{"membership": operatorID, "expected_version": 1}, "", 200)
	if details := x.call("GET", ticket, operator, nil, "", 200); details["has_thread_scope"] != true {
		t.Fatal("assigned operator has no thread scope")
	}
	x.call("GET", ticket+"/messages", owner, nil, "", 404)
	x.call("POST", ticket+"/assignment", owner, application.M{"membership": "", "expected_version": 2}, "", 404)
	x.call("POST", ticket+"/assignment", operator, application.M{"membership": operatorID, "expected_version": 2}, "", 403)
	x.call("POST", base+"/automations", owner, application.M{"trigger": "ticket.transition", "state": "working", "enabled": true}, "", 201)
	x.call("POST", ticket+"/transitions", operator, application.M{"state": "working", "expected_version": 2}, "", 200)
	x.call("POST", ticket+"/messages", operator, application.M{"kind": "note", "text": "Синтетическая внутренняя заметка"}, "qa-note-0001", 201)
	attachment := x.call("POST", base+"/attachments", operator, application.M{"ticket_ref": id}, "", 201)["attachment_ref"].(string)
	upload := base + "/attachments/" + attachment + "/upload"
	imageBytes := qaJPEG(t, "Synthetic EXIF QA metadata")
	result := x.record("PUT", upload, operator, imageBytes, map[string]string{"Content-Type": "image/jpeg", "X-File-Extension": ".jpg"})
	if result.Code != 202 {
		t.Fatalf("upload status=%d", result.Code)
	}
	content := base + "/attachments/" + attachment + "/content"
	x.call("GET", content, operator, nil, "", 404)
	if err := x.scanner().Scan(t.Context(), project, scanner{}); err != nil {
		t.Fatal(err)
	}
	if pending := x.record("GET", content, operator, nil, nil); pending.Code != 404 {
		t.Fatal("attachment was readable before worker publication")
	}
	if err := x.worker().PublishScanned(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	x.call("GET", otherBase+"/attachments/"+attachment+"/content", owner, nil, "", 404)
	clean := x.record("GET", content, operator, nil, nil)
	if clean.Code != 200 || clean.Header().Get("Content-Disposition") != "attachment; filename=image.jpg" || bytes.Contains(clean.Body.Bytes(), []byte("Synthetic EXIF QA metadata")) {
		t.Fatal("clean attachment projection is invalid")
	}
	if _, err := jpeg.Decode(bytes.NewReader(clean.Body.Bytes())); err != nil {
		t.Fatal("sanitized attachment no longer decodes")
	}
	send := x.call("POST", ticket+"/messages", operator, application.M{"kind": "reply", "text": "Ответ оператора"}, "qa-reply-0001", 201)
	if send["delivery_state"] != "queued" {
		t.Fatal("reply did not create an outbox record")
	}
	if err := x.worker().Work(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	if x.tg.sends != 0 {
		t.Fatal("worker accessed the wrong project")
	}
	search := x.call("GET", base+"/conversations?q="+url.QueryEscape(text), operator, nil, "", 200)
	if len(search["items"].([]any)) != 1 {
		t.Fatal("assigned operator cannot find the test conversation")
	}
	exportID := x.call("POST", base+"/exports", operator, application.M{"ticket_ref": id}, "", 202)["job_ref"].(string)
	if err := x.worker().Maintenance(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	exported := x.call("GET", base+"/exports/"+exportID, operator, nil, "", 200)
	if exported["status"] != "ready" || len(exported["items"].([]any)) != 3 {
		t.Fatal("export did not publish the authorized conversation snapshot")
	}
	x.call("POST", base+"/roles/operator/publish", owner, application.M{"permissions": []string{"tickets.read", "tickets.transition", "messages.read", "files.read"}, "expected_version": 0}, "", 200)
	if err := x.worker().Work(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	if x.tg.sends != 0 {
		t.Fatal("revoked capability did not stop pending delivery")
	}
	history := x.call("GET", ticket+"/messages", operator, nil, "", 200)
	messages := history["items"].([]any)
	if len(messages) != 3 || messages[0].(map[string]any)["text"] != text || messages[2].(map[string]any)["delivery_state"] != "failed" {
		t.Fatal("unexpected persisted message timeline")
	}
	customer := x.call("GET", base+"/customers/"+alias, operator, nil, "", 200)
	if customer["public_ref"] != alias {
		t.Fatal("unexpected customer projection")
	}
	notifications := x.call("GET", base+"/notifications", operator, nil, "", 200)
	if len(notifications["items"].([]any)) != 1 {
		t.Fatal("test must examine a nonempty notification projection")
	}
	audit := x.call("GET", base+"/audit", owner, nil, "", 200)
	serialized, err := json.Marshal([]application.M{queue, search, history, customer, notifications, audit, exported})
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{strconv.Itoa(telegramID), username, firstName, `"customer_id"`, `"telegram_id"`, `"address"`} {
		if strings.Contains(string(serialized), marker) || strings.Contains(logs.String(), marker) {
			t.Fatal("private marker found in API or application logs")
		}
	}
	x.call("POST", ticket+"/transitions", operator, application.M{"state": "paused", "expected_version": 3}, "", 200)
	proof := x.tg.proof
	update(ingress, 24, proof, 200)
	update(ingress, 24, proof, 200)
	var updates sync.WaitGroup
	for _, event := range []int{25, 26, 25} {
		updates.Go(func() { update(ingress, event, proof, 200) })
	}
	updates.Wait()
	secondChannel := x.call("POST", otherBase+"/integrations/telegram", owner, application.M{"token": security.Token()}, "", 201)["integration_ref"].(string)
	update("/ingress/telegram/"+other+"/"+secondChannel, 24, x.tg.proof, 200)
	if len(x.call("GET", otherBase+"/conversations", owner, nil, "", 200)["items"].([]any)) != 1 {
		t.Fatal("event validation was not scoped to the other project's channel")
	}
	paused := x.call("GET", ticket+"/messages", operator, nil, "", 200)["items"].([]any)
	if len(paused) != len(messages) || x.tg.sends != 0 ||
		x.call("GET", ticket, operator, nil, "", 200)["state"] != "paused" ||
		len(x.call("GET", base+"/conversations", operator, nil, "", 200)["items"].([]any)) != 1 {
		t.Fatal("paused updates surfaced before resume, generated delivery or created a new conversation")
	}
	x.call("POST", ticket+"/transitions", operator, application.M{"state": "working", "expected_version": 4}, "", 200)
	update(ingress, 24, proof, 200)
	after := x.call("GET", ticket+"/messages", operator, nil, "", 200)["items"].([]any)
	if len(after) != 6 || after[3].(map[string]any)["text"] != text+" 24" {
		t.Fatal("resumed conversation lost or duplicated held items")
	}
	distinct := map[any]bool{}
	for i, raw := range after[3:] {
		row := raw.(map[string]any)
		if row["seq"] != float64(i+4) || distinct[row["text"]] {
			t.Fatal("held items must be released in a stable contiguous sequence")
		}
		distinct[row["text"]] = true
	}
	x.call("POST", ticket+"/transitions", operator, application.M{"state": "paused", "expected_version": 5}, "", 200)
	update(ingress, 27, proof, 200)
	x.call("POST", ticket+"/transitions", operator, application.M{"state": "closed", "expected_version": 6}, "", 200)
	if closed := x.call("GET", ticket+"/messages", operator, nil, "", 200)["items"].([]any); len(closed) != 7 {
		t.Fatal("explicit close lost pending history")
	}
	x.call("POST", ticket+"/messages", operator, application.M{"kind": "note", "text": "Запрещено"}, "qa-post-close", 403)
	update(ingress, 23, proof, 200)
	again := x.call("GET", base+"/conversations?state=created", operator, nil, "", 200)["items"].([]any)
	if len(again) != 1 || again[0].(map[string]any)["participant_ref"] == alias {
		t.Fatal("anonymous participant reference was reused across conversations")
	}
}

func qaJPEG(t *testing.T, marker string) []byte {
	t.Helper()
	var body bytes.Buffer
	if err := jpeg.Encode(&body, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	raw := body.Bytes()
	// TIFF IFD0 with one ASCII ImageDescription field. The checked JPEG
	// remains a valid image with a real APP1/Exif metadata segment.
	exif := []byte("Exif\x00\x00II\x2a\x00\x08\x00\x00\x00\x01\x00\x0e\x01\x02\x00\x00\x00\x00\x00\x1a\x00\x00\x00\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(exif[20:24], uint32(len(marker)+1))
	exif = append(exif, marker...)
	exif = append(exif, 0)
	segment := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(exif)+2))
	result := append([]byte{}, raw[:2]...)
	result = append(result, segment...)
	result = append(result, exif...)
	return append(result, raw[2:]...)
}
