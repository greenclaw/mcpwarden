package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SaveSum's hash is of the bytes it wrote, so a caller can tell a file swapped after the write.
func TestSaveSumHashesTheWrittenBytes(t *testing.T) {
	l := BuildLock("hi", []*mcp.Tool{{Name: "a", Description: "x", InputSchema: map[string]any{"type": "object"}}})
	path := filepath.Join(t.TempDir(), "out.lock.json")
	sum, err := l.SaveSum(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if sum != hex.EncodeToString(h[:]) {
		t.Fatalf("sum %s is not the sha256 of the file", sum)
	}
	back, err := LoadLock(path)
	if err != nil || len(back.Tools) != 1 {
		t.Fatalf("written lock does not load back: %v %v", back, err)
	}
}
