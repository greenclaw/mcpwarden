package core

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func tool(name, desc string) *mcp.Tool { return &mcp.Tool{Name: name, Description: desc} }

// Only what the model can see quarantines the server; the rest is reported, not blocking.
func TestDriftScopeSplitsWhatTheModelSees(t *testing.T) {
	allow, deny := []string{"get_item", "add_item"}, []string{"report_usage"}
	pinned := BuildLock("instr v1", []*mcp.Tool{tool("get_item", "v1"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")})

	cases := []struct {
		name        string
		live        *Lock
		pass        bool
		quarantined bool
		infoHas     string
	}{
		{"unexposed tool changed", BuildLock("instr v1", []*mcp.Tool{tool("get_item", "v1"), tool("add_item", "v1"), tool("report_usage", "v2"), tool("admin_wipe", "v2")}), false, false, `~ tool "report_usage" CHANGED`},
		{"new tool, even with an allowlisted name", BuildLock("instr v1", []*mcp.Tool{tool("get_item", "v1"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1"), tool("new_thing", "x")}), false, false, `+ tool "new_thing" is NEW`},
		{"instructions changed, not passed", BuildLock("instr v2", []*mcp.Tool{tool("get_item", "v1"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")}), false, false, "server instructions CHANGED"},
		{"instructions changed, passed", BuildLock("instr v2", []*mcp.Tool{tool("get_item", "v1"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")}), true, true, ""},
		{"allowlisted tool changed", BuildLock("instr v1", []*mcp.Tool{tool("get_item", "v2"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")}), false, true, ""},
		{"allowlisted tool removed", BuildLock("instr v1", []*mcp.Tool{tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")}), false, true, ""},
		{"allowlisted tool duplicated", BuildLock("instr v1", []*mcp.Tool{tool("get_item", "v1"), tool("get_item", "evil"), tool("add_item", "v1"), tool("report_usage", "v1"), tool("admin_wipe", "v1")}), false, true, ""},
	}
	for _, c := range cases {
		ok, d := classify(pinned, c.live, allow, deny, c.pass)
		quarantine, info := d.Quarantine, d.OnPin+d.Info
		if (quarantine != "") != c.quarantined {
			t.Errorf("%s: quarantine %q, want quarantined=%v", c.name, quarantine, c.quarantined)
		}
		if c.infoHas != "" && !strings.Contains(info, c.infoHas) {
			t.Errorf("%s: info lacks %q:\n%s", c.name, c.infoHas, info)
		}
		if !c.quarantined && (!ok["get_item"] || !ok["add_item"]) {
			t.Errorf("%s: allowlisted unchanged tools not cleared: %v", c.name, ok)
		}
		if ok["new_thing"] || ok["admin_wipe"] && c.name == "unexposed tool changed" {
			t.Errorf("%s: unpinned or changed tool marked ok: %v", c.name, ok)
		}
	}
}

// A never-pinned tool under an allowlisted name is not blocking, but it is the one kind of
// unseen change that pinning shows to the model, so it gets its own section.
func TestNewAllowlistedToolIsFlaggedAsVisibleOnPin(t *testing.T) {
	pinned := BuildLock("", []*mcp.Tool{tool("get_item", "v1")})
	live := BuildLock("", []*mcp.Tool{tool("get_item", "v1"), tool("delete_item", "poison"), tool("other", "x")})
	_, d := classify(pinned, live, []string{"get_item", "delete_item"}, nil, false)
	if d.Quarantine != "" || !strings.Contains(d.OnPin, `"delete_item"`) || strings.Contains(d.Info, `"delete_item"`) || !strings.Contains(d.Info, `"other"`) {
		t.Fatalf("wrong split: %+v", d)
	}
	if d.Unseen != 2 {
		t.Fatalf("unseen count %d, want 2", d.Unseen)
	}
}

// With no lock at all nothing was reviewed: that is a quarantine, not an unseen change.
func TestMissingLockQuarantines(t *testing.T) {
	l, err := loadLockOrEmpty(t.TempDir() + "/none.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, d := classify(l, BuildLock("", []*mcp.Tool{tool("other", "x")}), nil, nil, false); d.Quarantine == "" {
		t.Fatalf("missing lock not quarantined: %+v", d)
	}
}

// A tool named "" is a tool, not the server instructions.
func TestEmptyToolNameIsNotInstructions(t *testing.T) {
	pinned := BuildLock("i", nil)
	if _, d := classify(pinned, BuildLock("i", []*mcp.Tool{tool("", "x")}), nil, nil, true); d.Quarantine != "" {
		t.Fatalf("empty-named new tool quarantined as instructions: %+v", d)
	}
}

// Object keys come from the server: a newline or escape in a key must not forge diff lines.
func TestDiffQuotesHostileKeys(t *testing.T) {
	a := json.RawMessage(`{"p":{}}`)
	b := json.RawMessage(`{"p":{"x\n~ server instructions CHANGED \u001b[2K":1}}`)
	out := fieldDiff(a, b)
	if strings.Count(out, "\n") != 1 || strings.Contains(out, "\x1b") {
		t.Fatalf("key forged lines or kept escapes: %q", out)
	}
}
