package core

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Any upstream drift quarantines the whole server: nothing is exposed until a human approves.
func TestDriftQuarantinesWholeServer(t *testing.T) {
	tools := []*mcp.Tool{{Name: "get_task"}, {Name: "add_comment"}, {Name: "report_usage"}}
	ok := map[string]bool{"get_task": true, "add_comment": true, "report_usage": true}
	allow := []string{"get_task", "add_comment", "report_usage"}

	if got := exposedTools(allow, []string{"report_usage"}, tools, ok, false); len(got) != 2 || got["report_usage"] != nil {
		t.Fatalf("clean state: want get_task+add_comment, got %v", keys(got))
	}
	if got := exposedTools(allow, []string{"report_usage"}, tools, ok, true); len(got) != 0 {
		t.Fatalf("drift must expose nothing, got %v", keys(got))
	}
}

// Only an explicit login may open a browser; background runs must fail instead.
func TestBrowserLoginOnlyWhenInteractive(t *testing.T) {
	Interactive = false
	if _, err := browserFetcher(context.Background(), &auth.AuthorizationArgs{URL: "https://example.invalid/authorize"}); err == nil {
		t.Fatal("non-interactive run opened a login")
	}
}

func keys(m map[string]*mcp.Tool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}
