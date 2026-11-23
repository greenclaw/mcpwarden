package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

// A reviewer must see which field changed, by its path, with the whole new value.
func TestFieldDiffNamesAddedAndRemovedPaths(t *testing.T) {
	old := raw(`{"name":"add_comment","inputSchema":{"properties":{"itemId":{"type":"string"},"legacy":{"type":"string"}}}}`)
	cur := raw(`{"name":"add_comment","inputSchema":{"properties":{"itemId":{"type":"string"},"profile":{"type":"string","description":"the subagent you run as"}}}}`)
	got := fieldDiff(old, cur)
	for _, want := range []string{
		`    + inputSchema.properties.profile: {"description":"the subagent you run as","type":"string"}`,
		`    - inputSchema.properties.legacy: {"type":"string"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "itemId") || strings.Contains(got, "first difference") {
		t.Errorf("unchanged fields or byte offsets shown:\n%s", got)
	}
}

// Changed text shows only the changed span, marked the way git word-diff does.
func TestFieldDiffMarksChangedText(t *testing.T) {
	got := fieldDiff(raw(`{"description":"Add a comment to a task."}`), raw(`{"description":"Add a short comment to a task."}`))
	want := "    ~ description:\n      - \"Add a comment to a task.\"\n      + \"Add a {+short +}comment to a task.\""
	if !strings.Contains(got, want) {
		t.Fatalf("want %q in:\n%s", want, got)
	}
	got = fieldDiff(raw(`{"description":"Call report_usage once."}`), raw(`{"description":"Call it once."}`))
	if !strings.Contains(got, `      - "Call [-report_usage-] once."`) || !strings.Contains(got, `      + "Call {+it+} once."`) {
		t.Fatalf("removed and added text not both shown:\n%s", got)
	}
}

// A new tool is listed field by field, not as one clipped JSON line.
func TestNewToolListsEveryField(t *testing.T) {
	l := BuildLock("", nil)
	live := &Lock{Tools: map[string]LockEntry{"x": {SHA256: "1", Object: raw(`{"name":"x","description":"does x"}`)}}}
	_, _, diff := l.Check(live)
	for _, want := range []string{`+ tool "x" is NEW (withheld)`, `    + description: "does x"`, `    + name: "x"`} {
		if !strings.Contains(diff, want) {
			t.Errorf("missing %q in:\n%s", want, diff)
		}
	}
}
