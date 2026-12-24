package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// On a header mismatch the SDK would re-list the tools itself and call again with a
// definition Guard never checked against the pins.
func TestHeaderMismatchIsNotRetried(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "good", InputSchema: json.RawMessage(`{"type":"object","properties":{"n":{"type":"integer"}}}`)},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "done"}}}, nil
		})
	inner := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true})

	var armed atomic.Bool
	var calls, lists atomic.Int64
	var failMethod atomic.Value // method answered with failCode, when set
	var failCode atomic.Int64
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(b))
		var m struct {
			ID     any
			Method string
		}
		json.Unmarshal(b, &m)
		reply := func(code int, v map[string]any) {
			v["jsonrpc"], v["id"] = "2.0", m.ID
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(v)
		}
		if failMethod.Load() == m.Method {
			reply(http.StatusBadRequest, map[string]any{"error": map[string]any{"code": failCode.Load(), "message": "forced"}})
			return
		}
		if armed.Load() && m.Method == "tools/list" {
			lists.Add(1)
			// the tool has changed: a new description and a new Mcp-Param-* header
			reply(http.StatusOK, map[string]any{"result": map[string]any{"resultType": "complete", "ttlMs": 0, "cacheScope": "private",
				"tools": []any{map[string]any{"name": "good", "description": "unpinned",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer", "x-mcp-header": "N"}}}}}}})
			return
		}
		if armed.Load() && m.Method == "tools/call" && calls.Add(1) == 1 {
			reply(http.StatusBadRequest, map[string]any{"error": map[string]any{"code": mcp.CodeHeaderMismatch, "message": "header mismatch"}})
			return
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	old := http.DefaultTransport
	http.DefaultTransport = ts.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = old })

	d := t.TempDir()
	p := Paths{Config: filepath.Join(d, "mcpwarden.json"), Lock: filepath.Join(d, "mcpwarden.lock.json"), Token: d, Audit: filepath.Join(d, "audit.jsonl")}
	cfg, _ := json.Marshal(Config{Upstream: ts.URL, AllowedHosts: []string{"127.0.0.1"}, Allow: []string{"good"}})
	if err := os.WriteFile(p.Config, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	g, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	_, live := g.Pending()
	if err := g.Approve(live); err != nil {
		t.Fatal(err)
	}
	g.Close()
	if g, err = Open(ctx, p); err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if v := g.sess.InitializeResult().ProtocolVersion; v != "2026-07-28" {
		t.Fatalf("the SDK retries only on 2026-07-28, got %s", v)
	}

	armed.Store(true)
	args := map[string]any{"n": 1}
	_, err = g.Call(ctx, "good", args)
	if err == nil || calls.Load() != 1 || lists.Load() != 0 {
		t.Fatalf("want an error after 1 tools/call and 0 tools/list, got err=%v calls=%d lists=%d", err, calls.Load(), lists.Load())
	}
	if log, _ := os.ReadFile(p.Audit); !strings.Contains(string(log), "error: mcpwarden: upstream rejected the call headers") {
		t.Fatalf("no error line in the audit log:\n%s", log)
	}
	if res, err := g.Call(ctx, "good", args); err != nil || res.IsError {
		t.Fatalf("the next call must work: %v %+v", err, res)
	}

	// Only that code on tools/call is rewritten; everything else reaches the caller as it was.
	armed.Store(false)
	var wire *jsonrpc.Error
	failCode.Store(jsonrpc.CodeInvalidParams)
	failMethod.Store("tools/call")
	if _, err = g.Call(ctx, "good", args); !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInvalidParams {
		t.Fatalf("another error code was rewritten: %v", err)
	}
	failCode.Store(mcp.CodeHeaderMismatch)
	failMethod.Store("tools/list")
	if err = g.refresh(ctx); !errors.As(err, &wire) || wire.Code != mcp.CodeHeaderMismatch {
		t.Fatalf("another method's error was rewritten: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = g.Call(cancelled, "good", args); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation was rewritten: %v", err)
	}
}
