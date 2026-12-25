package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ClosedTool is a pinned tool the config keeps from the model. Everything in Tool is the server's text.
type ClosedTool struct {
	Tool   mcp.Tool
	Denied bool // in deny; otherwise it is closed because allow lacks it
}

// ClosedList is what the last review pinned and the config does not expose.
type ClosedList struct {
	Version string // server version recorded with the pins, "" when unknown
	Pinned  int    // all pinned tools, open ones included
	Tools   []ClosedTool
}

// Closed reads only the config and the lock: no network, no token, no audit log, nothing written.
func Closed(p Paths) (*ClosedList, error) {
	b, err := os.ReadFile(p.Config)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Config, err)
	}
	lock, err := LoadLock(p.Lock)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("nothing is pinned yet (no %s): run `review` first", p.Lock)
	case err != nil:
		return nil, fmt.Errorf("%s: %w", p.Lock, err)
	case lock.Tools == nil:
		return nil, fmt.Errorf("%s: not a lock file, it has no \"tools\"", p.Lock)
	}
	out := &ClosedList{Pinned: len(lock.Tools)}
	if lock.Server != nil {
		out.Version = lock.Server.Version
	}
	for name, e := range lock.Tools {
		denied := slices.Contains(cfg.Deny, name)
		if !denied && slices.Contains(cfg.Allow, name) {
			continue
		}
		c := ClosedTool{Denied: denied}
		if err := json.Unmarshal(e.Object, &c.Tool); err != nil {
			return nil, fmt.Errorf("%s: pinned tool %+q: %w", p.Lock, name, err)
		}
		if c.Tool.Name != name {
			return nil, fmt.Errorf("%s: pinned tool %+q holds the definition of another tool", p.Lock, name)
		}
		out.Tools = append(out.Tools, c)
	}
	sort.Slice(out.Tools, func(i, j int) bool { return out.Tools[i].Tool.Name < out.Tools[j].Tool.Name })
	return out, nil
}
