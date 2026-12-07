package domain

import "testing"

func TestWorkflow(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		valid bool
	}{{"closed", "working", false}, {"working", "paused", true}, {"paused", "working", true}, {"created", "working", false}, {"working", "closed", true}} {
		if CanTransition(c.a, c.b) != c.valid {
			t.Fatal(c)
		}
	}
}
