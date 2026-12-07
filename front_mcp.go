package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/greenclaw/mcpwarden/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serveMCP exposes the guard to Claude Code as an MCP stdio server.
func serveMCP(ctx context.Context, g *core.Guard) error {
	srv := mcp.NewServer(&mcp.Implementation{Name: "mcpwarden", Version: "0.0.1"},
		&mcp.ServerOptions{Instructions: g.Instructions()})
	var mu sync.Mutex
	exposed := map[string]bool{} // nosemgrep: trailofbits.go.iterate-over-empty-map.iterate-over-empty-map -- reassigned to the live tool set on every sync
	sync := func() {
		mu.Lock()
		defer mu.Unlock()
		now := map[string]bool{}
		for _, t := range g.Tools() {
			now[t.Name] = addTool(srv, g, t)
		}
		for n := range exposed {
			if !now[n] {
				srv.RemoveTools(n)
			}
		}
		exposed = now
	}
	g.SetOnChange(sync) // before the first sync, so no change falls between them
	sync()              // ponytail: instructions are fixed per downstream session; a changed one is only withheld on next start
	return srv.Run(ctx, &mcp.StdioTransport{})
}

func addTool(srv *mcp.Server, g *core.Guard, t *mcp.Tool) (ok bool) {
	defer func() { // AddTool panics on a malformed upstream schema; skip that tool instead of dying
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "mcpwarden: skipping tool", t.Name, ":", r)
			ok = false
		}
	}()
	c := *t
	c.Meta = nil
	c.Icons = nil // the client might fetch icon URLs outside allowed_hosts
	srv.AddTool(&c, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args map[string]any
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return nil, err
			}
		}
		return g.Call(ctx, req.Params.Name, args)
	})
	return true
}
