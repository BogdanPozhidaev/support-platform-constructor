package tests

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"supportplatform/internal/application"
)

func TestPreProductionLoadSmoke(t *testing.T) {
	if os.Getenv("SUPPORT_TEST_LOAD_SMOKE") != "1" {
		t.Skip("set SUPPORT_TEST_LOAD_SMOKE=1 for the bounded synthetic load")
	}
	x := acceptanceRig(t)
	owner, _ := x.newAccount()
	project := x.newProject(owner, "Load fixture")
	base := "/v1/projects/" + project
	id := x.call("POST", base+"/conversations", owner, application.M{"text": "synthetic input"}, "load-ticket-01", 201)["id"].(string)
	path := base + "/conversations/" + id
	x.call("POST", path+"/claim", owner, application.M{"expected_version": 1}, "", 200)
	x.call("POST", path+"/transitions", owner, application.M{"state": "working", "expected_version": 2}, "", 200)

	server := httptest.NewServer(x.api)
	defer server.Close()
	client := server.Client()
	client.Timeout = 10 * time.Second
	today := time.Now().UTC()
	format := "2006-01-02"
	scenarios := []struct {
		name, method, path, body string
		status                   int
	}{
		{"queue", "GET", base + "/conversations", "", 200},
		{"messages", "GET", path + "/messages", "", 200},
		{"note", "POST", path + "/messages", "{\"kind\":\"note\",\"text\":\"synthetic load note\"}", 201},
		{"analytics", "GET", base + "/analytics?from=" + today.AddDate(0, 0, -6).Format(format) + "&to=" + today.AddDate(0, 0, 1).Format(format) + "&timezone=UTC&bucket=day", "", 200},
	}
	const requests = 20
	const parallel = 4
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for _, scenario := range scenarios {
		var group sync.WaitGroup
		var results [requests]time.Duration
		failures := make(chan error, requests)
		for worker := range parallel {
			group.Go(func() {
				for i := worker; i < requests; i += parallel {
					req, err := http.NewRequestWithContext(t.Context(), scenario.method, server.URL+scenario.path, bytes.NewBufferString(scenario.body))
					if err != nil {
						failures <- err
						continue
					}
					req.Header.Set("Authorization", "Bearer "+owner)
					if scenario.body != "" {
						req.Header.Set("Content-Type", "application/json")
						req.Header.Set("Idempotency-Key", fmt.Sprintf("load-note-%03d", i))
					}
					start := time.Now()
					response, err := client.Do(req)
					if err != nil {
						failures <- err
						continue
					}
					_, err = io.Copy(io.Discard, response.Body)
					response.Body.Close()
					results[i] = time.Since(start)
					if response.StatusCode != scenario.status {
						failures <- fmt.Errorf("HTTP %d", response.StatusCode)
					} else if err != nil {
						failures <- err
					}
				}
			})
		}
		group.Wait()
		close(failures)
		for err := range failures {
			t.Errorf("%s request failed: %v", scenario.name, err)
		}
		slices.Sort(results[:])
		t.Logf("pp-load %s n=%d parallel=%d p50=%s p95=%s max=%s", scenario.name, requests, parallel,
			results[9].Round(time.Microsecond), results[18].Round(time.Microsecond), results[19].Round(time.Microsecond))
	}
	runtime.ReadMemStats(&after)
	t.Logf("pp-load runtime heap_start_bytes=%d heap_end_bytes=%d pooled_connections=%d", before.HeapAlloc, after.HeapAlloc, x.svc.DB.Stat().TotalConns())
	history := x.call("GET", path+"/messages", owner, nil, "", 200)["items"].([]any)
	if len(history) != requests+1 {
		t.Fatal("parallel notes did not produce the expected sequence")
	}
}
