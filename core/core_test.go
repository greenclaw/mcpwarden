package core

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPinAndRedact(t *testing.T) {
	c, _ := Canonical(map[string]any{"b": 1.0, "a": "<x>", "n": 1e21})
	if string(c) != `{"a":"<x>","b":1,"n":1e+21}` {
		t.Fatalf("canonical: %s", c)
	}
	schema := map[string]any{"type": "object"}
	old := BuildLock("hi", []*mcp.Tool{{Name: "a", Description: "x", InputSchema: schema}, {Name: "gone", InputSchema: schema}})
	live := BuildLock("hi!", []*mcp.Tool{{Name: "a", Description: "y", InputSchema: schema}, {Name: "new", InputSchema: schema}})
	ok, instrOK, diff := old.Check(live)
	if len(ok) != 0 || instrOK {
		t.Fatalf("nothing should pass: %v %v", ok, instrOK)
	}
	for _, want := range []string{`~ tool "a" CHANGED`, `      - "[-x-]"`, `      + "{+y+}"`, `      + "hi{+!+}"`, `+ tool "new" is NEW`, `- tool "gone" was REMOVED`, `instructions CHANGED`} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff lacks %q:\n%s", want, diff)
		}
	}
	if ok, instrOK, diff := old.Check(old); len(ok) != 2 || !instrOK || diff != "" {
		t.Fatalf("self-check failed: %v %v %q", ok, instrOK, diff)
	}
	r := Redact(map[string]any{"q": "Bearer abc.def", "access_token": "x", "n": []any{"eyJhbGciOiJSUzI1.eyJzdWIiOiIxMjM0.sig"}, "ok": "plain"})
	got := r.(map[string]any)
	if got["q"] != "[REDACTED]" || got["access_token"] != "[REDACTED]" || got["n"].([]any)[0] != "[REDACTED]" || got["ok"] != "plain" {
		t.Fatalf("redact: %v", got)
	}
}
