package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net/http"
	"os"
	"testing"
	"time"

	"supportplatform/internal/adapters"
	"supportplatform/internal/application"
)

func TestRealObjectStorageAndScanner(t *testing.T) {
	endpoint, pass, antivirus := os.Getenv("SUPPORT_TEST_S3_ENDPOINT"), os.Getenv("SUPPORT_TEST_S3_SECRET"), os.Getenv("SUPPORT_TEST_CLAMD_ADDR")
	if endpoint == "" || pass == "" || antivirus == "" {
		t.Skip("requires isolated S3 and ClamAV services")
	}
	x := acceptanceRig(t)
	relay := os.Getenv("SUPPORT_TEST_SMTP_ADDR")
	if relay == "" {
		t.Fatal("isolated SMTP relay is required")
	}
	x.svc.Mail = realMailbox{x.mail, adapters.SMTP{Addr: relay, From: "support@example.invalid", Local: true}}
	objects, err := adapters.NewObjects(endpoint, "support-private", "app-storage", pass, false)
	if err != nil {
		t.Fatal(err)
	}
	x.svc.Blobs = objects
	owner, email := x.newAccount()
	project := x.newProject(owner, "Real quarantine")
	foreign := x.newProject(owner, "Isolated files")
	x.addOperator(project, owner)
	prior := x.mail.last
	x.call("POST", "/v1/auth/password/reset", "", application.M{"email": email}, "", 202)
	if x.mail.last == prior || len(x.mail.last) < 20 {
		t.Fatal("reset proof was not accepted by the SMTP relay")
	}
	base := "/v1/projects/" + project
	ticket := x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic note"}, "real-files-01", 201)["id"].(string)
	x.call("POST", base+"/conversations/"+ticket+"/claim", owner, application.M{"expected_version": 1}, "", 200)
	for _, sample := range []struct {
		trailer, state string
	}{{"", "ready"}, {"support-platform-benign-scan-fixture", "rejected"}} {
		id := x.call("POST", base+"/attachments", owner, application.M{"ticket_ref": ticket}, "", 201)["attachment_ref"].(string)
		path := base + "/attachments/" + id
		raw := append(qaJPEG(t, "synthetic original description"), sample.trailer...)
		if result := x.record("PUT", path+"/upload", owner, raw, map[string]string{"Content-Type": "image/jpeg", "X-File-Extension": ".jpg"}); result.Code != 202 {
			t.Fatal("real quarantine upload failed")
		}
		rawKey := project + "/" + id + "/raw"
		cleanKey := project + "/" + id + "/clean"
		t.Cleanup(func() {
			ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
			defer stop()
			_ = objects.Delete(ctx, rawKey)
			_ = objects.Delete(ctx, cleanKey)
		})
		anonymous, err := http.Get("http://" + endpoint + "/support-private/" + rawKey)
		if err != nil {
			t.Fatal(err)
		}
		anonymous.Body.Close()
		if anonymous.StatusCode != 401 && anonymous.StatusCode != 403 {
			t.Fatal("S3 did not deny anonymous access to the existing raw object")
		}
		x.call("GET", path+"/content", owner, nil, "", 404)
		if err = x.scanner().Scan(t.Context(), project, adapters.Clamd{Addr: antivirus}); err != nil {
			t.Fatal("real ClamAV did not return a definitive result", err)
		}
		x.call("GET", path+"/content", owner, nil, "", 404)
		if err = x.worker().Maintenance(t.Context(), project); err != nil {
			t.Fatal("real storage publication failed", err)
		}
		if result := x.call("GET", path, owner, nil, "", 200)["state"]; result != sample.state {
			t.Fatalf("scan state: got %v, want %s", result, sample.state)
		}
		x.call("GET", "/v1/projects/"+foreign+"/attachments/"+id+"/content", owner, nil, "", 404)
		content := x.record("GET", path+"/content", owner, nil, nil)
		if sample.state == "ready" && (content.Code != 200 || bytes.Contains(content.Body.Bytes(), []byte("synthetic original description"))) ||
			sample.state == "rejected" && content.Code != 404 {
			t.Fatal("unexpected projection after real scanner")
		}
		if _, err := objects.Get(t.Context(), rawKey); err == nil {
			t.Fatal("worker retained a processed raw object")
		}
		if sample.state == "ready" {
			backup := append([]byte(nil), content.Body.Bytes()...)
			checksum := sha256.Sum256(backup)
			if err = objects.Delete(t.Context(), cleanKey); err != nil {
				t.Fatal(err)
			}
			if missing := x.record("GET", path+"/content", owner, nil, nil); missing.Code == 200 {
				t.Fatal("missing binary object was reported as readable")
			}
			if err = objects.Put(t.Context(), cleanKey, backup); err != nil {
				t.Fatal(err)
			}
			restored := x.record("GET", path+"/content", owner, nil, nil)
			if restored.Code != 200 || sha256.Sum256(restored.Body.Bytes()) != checksum {
				t.Fatal("restored object did not match its stored digest and DB reference")
			}
		}
		x.call("DELETE", path, owner, nil, "", 200)
		if err = x.worker().Maintenance(t.Context(), project); err != nil {
			t.Fatal(err)
		}
		if _, err := objects.Get(t.Context(), cleanKey); err == nil {
			t.Fatal("worker retained a deleted clean object")
		}
	}
}

type realMailbox struct {
	capture *mailbox
	sender  adapters.SMTP
}

func (m realMailbox) Send(ctx context.Context, address, kind, value string) error {
	if err := m.sender.Send(ctx, address, kind, value); err != nil {
		return err
	}
	return m.capture.Send(ctx, address, kind, value)
}
