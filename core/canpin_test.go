package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanPin(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	for _, c := range []struct {
		name     string
		lock     os.FileMode // 0: no lock file yet
		dir      os.FileMode
		writable bool
	}{
		{"own lock", 0o644, 0o755, true},
		{"first pin in an own dir", 0, 0o755, true},
		{"read-only lock", 0o444, 0o755, false},
		{"first pin in a read-only dir", 0, 0o555, false},
		{"own lock in a read-only dir", 0o644, 0o555, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			lock := filepath.Join(dir, "mcpwarden.lock.json")
			if c.lock != 0 {
				if err := os.WriteFile(lock, []byte("{}"), c.lock); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(dir, c.dir); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			before, _ := os.ReadDir(dir)

			g := &Guard{paths: Paths{Lock: lock}}
			err := g.CanPin()
			if (err == nil) != c.writable {
				t.Fatalf("CanPin() = %v, want writable %v", err, c.writable)
			}
			if err != nil && !strings.Contains(err.Error(), "review -out FILE") {
				t.Errorf("no way to pin in %q", err)
			}
			g.cfg.ReviewHint = "run the installer"
			if err := g.CanPin(); err != nil && !strings.Contains(err.Error(), "run the installer") {
				t.Errorf("the configured review hint is missing in %q", err)
			}

			// Asking must leave no trace: no lock created, none truncated, no probe file left.
			if after, _ := os.ReadDir(dir); len(after) != len(before) {
				t.Errorf("CanPin left files behind: %v", after)
			}
			if b, _ := os.ReadFile(lock); c.lock != 0 && string(b) != "{}" {
				t.Errorf("CanPin changed the lock to %q", b)
			}
		})
	}
}
