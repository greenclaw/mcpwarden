package core

import (
	"path/filepath"
	"testing"
)

// One token per upstream: two guarded servers never share or overwrite a token, and a
// token can only be presented to the upstream it was issued for.
func TestTokenPathIsPerUpstream(t *testing.T) {
	dir := t.TempDir()
	a := tokenPath(dir, "https://mcp.example.com/mcp")
	b := tokenPath(dir, "https://other.example.org/mcp")
	if a == b {
		t.Fatal("two upstreams share a token file")
	}
	if a != tokenPath(dir, "https://mcp.example.com/mcp") {
		t.Fatal("token path is not stable")
	}
	if filepath.Dir(filepath.Dir(a)) != dir {
		t.Fatalf("token outside the state dir: %s", a)
	}
}
