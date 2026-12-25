package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// An unreadable or damaged config or lock is an error, never a shorter list.
func TestClosedRefusesDamagedFiles(t *testing.T) {
	good, bad := `{"allow":["a"]}`, `{"tools":{"b":{"sha256":"x","object":`
	for _, c := range []struct{ name, config, lock, want string }{
		{"no config", "", `{"tools":{}}`, "mcpwarden.json"},
		{"broken config", "{", `{"tools":{}}`, "mcpwarden.json"},
		{"no lock", good, "", "nothing is pinned yet"},
		{"broken lock", good, "{", "mcpwarden.lock.json"},
		{"lock without tools", good, "{}", "mcpwarden.lock.json"},
		{"null tool", good, bad + `null}}}`, "mcpwarden.lock.json"},
		{"tool of another name", good, bad + `{"name":"a"}}}}`, "mcpwarden.lock.json"},
		{"tool of a wrong type", good, bad + `{"name":"b","description":1}}}}`, "mcpwarden.lock.json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			p := Paths{Config: filepath.Join(dir, "mcpwarden.json"), Lock: filepath.Join(dir, "mcpwarden.lock.json")}
			for path, text := range map[string]string{p.Config: c.config, p.Lock: c.lock} {
				if text == "" {
					continue
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if l, err := Closed(p); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %+v, %v; want an error with %q", l, err, c.want)
			}
		})
	}
}

// What Closed calls open is what the guard exposes, and the other way round.
func TestClosedIsTheComplementOfExposed(t *testing.T) {
	tools := []*mcp.Tool{{Name: "open"}, {Name: "denied"}, {Name: "both"}, {Name: "neither"}}
	cfg := Config{Allow: []string{"open", "both", "ghost"}, Deny: []string{"denied", "both"}}
	dir := t.TempDir()
	p := Paths{Config: filepath.Join(dir, "mcpwarden.json"), Lock: filepath.Join(dir, "mcpwarden.lock.json")}
	b, _ := Canonical(cfg)
	if err := os.WriteFile(p.Config, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := BuildLock("", tools).Save(p.Lock); err != nil {
		t.Fatal(err)
	}
	l, err := Closed(p)
	if err != nil {
		t.Fatal(err)
	}
	ok := map[string]bool{"open": true, "denied": true, "both": true, "neither": true}
	exposed := exposedTools(cfg.Allow, cfg.Deny, tools, ok, false)
	if l.Pinned != len(tools) || len(l.Tools)+len(exposed) != len(tools) {
		t.Fatalf("%d pinned, %d closed, %d exposed", l.Pinned, len(l.Tools), len(exposed))
	}
	for _, c := range l.Tools {
		if exposed[c.Tool.Name] != nil {
			t.Errorf("%s is both closed and exposed", c.Tool.Name)
		}
		if c.Denied != (c.Tool.Name != "neither") {
			t.Errorf("%s: denied %v", c.Tool.Name, c.Denied)
		}
	}
}
