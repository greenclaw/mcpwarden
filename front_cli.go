package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/greenclaw/mcpwarden/core"
)

// cliTools prints exposed tool names with our own summary, never upstream text.
func cliTools(g *core.Guard) {
	for _, t := range g.Tools() {
		fmt.Printf("%s\t%s\n", t.Name, g.Summary(t.Name))
	}
}

func cliCall(ctx context.Context, g *core.Guard, tool, rawArgs string) error {
	var args map[string]any
	if rawArgs != "" {
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return fmt.Errorf("arguments must be a JSON object: %w", err)
		}
	}
	res, err := g.Call(ctx, tool, args)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}
