package core

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// "Out-of-scope parameter" is the most successful MCP attack type: the model is talked
// into sending a key the pinned schema never declared (system prompt, model, usage...).
func TestUndeclaredArgumentKeysAreRefused(t *testing.T) {
	tool := &mcp.Tool{Name: "add_comment", InputSchema: json.RawMessage(
		`{"type":"object","properties":{"itemId":{"type":"string"},"content":{"type":"string"}}}`)}

	if bad := undeclaredKeys(tool, map[string]any{"itemId": "x", "content": "hi"}); len(bad) != 0 {
		t.Fatalf("declared keys refused: %v", bad)
	}
	bad := undeclaredKeys(tool, map[string]any{"itemId": "x", "model": "opus", "tokens": 1})
	if len(bad) != 2 || bad[0] != "model" || bad[1] != "tokens" {
		t.Fatalf("want [model tokens], got %v", bad)
	}
}
