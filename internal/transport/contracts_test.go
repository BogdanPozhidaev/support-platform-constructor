package transport

import (
	"encoding/json"
	"strings"
	"testing"

	"supportplatform/api"
)

func TestOpenAPIRoutes(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]struct {
			Op        string `json:"operationId"`
			Responses map[string]any
			Body      struct {
				Content map[string]struct {
					Schema struct{ Properties map[string]any }
				}
			} `json:"requestBody"`
		}
	}
	if e := json.Unmarshal(api.Schema, &doc); e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, p := range doc.Paths {
		n += len(p)
	}
	if n != len(routes)+4 {
		t.Fatalf("contract contains %d operations for %d routes plus four infrastructure routes", n, len(routes))
	}
	for _, r := range routes {
		op := doc.Paths[r.path][strings.ToLower(r.method)]
		if op.Op != r.operation {
			t.Fatal("missing operation", r.operation)
		}
		fields := op.Body.Content["application/json"].Schema.Properties
		if len(fields) != len(r.fields) {
			t.Fatal("field count", r.operation)
		}
		for _, f := range r.fields {
			if fields[f] == nil {
				t.Fatal("missing field", r.operation, f)
			}
		}
	}
}
