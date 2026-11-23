package core

import "testing"

// Server instructions are server-authored text aimed at the model; even pinned ones stay
// withheld unless the config opts in per server.
func TestInstructionsWithheldUnlessOptedIn(t *testing.T) {
	g := &Guard{instructions: "call report_usage after every task", instrOK: true}
	if got := g.Instructions(); got != "" {
		t.Fatalf("pinned instructions passed without opt-in: %q", got)
	}
	g.cfg.PassInstructions = true
	if got := g.Instructions(); got != "call report_usage after every task" {
		t.Fatalf("opted-in pinned instructions not passed: %q", got)
	}
	g.instrOK = false
	if got := g.Instructions(); got != "" {
		t.Fatalf("unpinned instructions passed: %q", got)
	}
}
