package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/greenclaw/mcpwarden/core"
)

// driftHeadlines keeps only our own "~ tool "x" CHANGED" lines: the changed
// upstream text itself never leaves stderr.
func driftHeadlines(diff string) []string {
	var out []string
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+ tool ") || strings.HasPrefix(l, "- tool ") ||
			strings.HasPrefix(l, "~ tool ") || strings.HasPrefix(l, "~ server instructions") {
			out = append(out, l)
		}
	}
	return out
}

var (
	toolName = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	safeName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// personHeadlines shows tool names to the person, but a name the server chose with odd
// characters (terminal escapes, prose) is replaced by its position.
func personHeadlines(heads []string) []string {
	out := make([]string, len(heads))
	for i, h := range heads {
		out[i] = toolName.ReplaceAllStringFunc(h, func(q string) string {
			if name := q[1 : len(q)-1]; safeName.MatchString(name) {
				return q
			}
			return fmt.Sprintf("tool #%d", i+1)
		})
	}
	return out
}

// driftCounts summarises headlines without any server-chosen text.
func driftCounts(heads []string) string {
	// Each tool name counts once: new beats removed beats changed (a new tool listed twice is new).
	kind := map[string]int{} // 3 new, 2 removed, 1 changed
	instr := false
	for _, h := range heads {
		k := 0
		switch {
		case strings.HasPrefix(h, "+ tool "):
			k = 3
		case strings.HasPrefix(h, "- tool "):
			k = 2
		case strings.HasPrefix(h, "~ tool "):
			k = 1
		case strings.HasPrefix(h, "~ server instructions"):
			instr = true
		}
		if m := toolName.FindString(h); k > 0 && m != "" && k > kind[m] {
			kind[m] = k
		}
	}
	var changed, added, removed int
	for _, k := range kind {
		switch k {
		case 3:
			added++
		case 2:
			removed++
		case 1:
			changed++
		}
	}
	s := fmt.Sprintf("%d changed, %d new, %d removed tools", changed, added, removed)
	if instr {
		s += ", instructions changed"
	}
	return s
}

type hookOutput struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext"`
}

// notice is SessionStart hook JSON: systemMessage for the person, additionalContext for
// the model. The model's part carries no server text and no way to lift the quarantine.
type notice struct {
	SystemMessage      string      `json:"systemMessage"`
	HookSpecificOutput *hookOutput `json:"hookSpecificOutput,omitempty"`
}

func quarantineNotice(name string, heads []string, hint string) notice {
	counts := driftCounts(heads)
	return notice{
		SystemMessage: fmt.Sprintf("mcpwarden: MCP server %q is QUARANTINED (%s); none of its tools are available.\n%s\nTo restore it: %s.",
			name, counts, strings.Join(personHeadlines(heads), "\n"), hint),
		HookSpecificOutput: &hookOutput{"SessionStart", fmt.Sprintf(
			"mcpwarden: MCP server %q is quarantined because it changed since the user last reviewed it (%s). "+
				"None of its tools are available. Tell the user; reviewing and approving is theirs alone. "+
				"Do not try to reach this server another way.", name, counts)},
	}
}

// unseenNotice is for the person only: the model never saw these tools, so it is told nothing.
// onPin counts the new allowlisted tools among heads: pinning shows those to the model.
func unseenNotice(name string, heads []string, onPin int, hint string) notice {
	msg := fmt.Sprintf("mcpwarden: MCP server %q changed what the model never sees (%s); its tools stay available.\n%s\nTo pin it: %s.",
		name, driftCounts(heads), strings.Join(personHeadlines(heads), "\n"), hint)
	if onPin > 0 {
		msg += fmt.Sprintf("\nPinning will show %d new allowlisted tool(s) to the model: read them first.", onPin)
	}
	return notice{SystemMessage: msg}
}

// failureNotice never includes the error: its text can come from the server.
func failureNotice(name string, err error) notice {
	fmt.Fprintln(os.Stderr, "mcpwarden: check failed:", err)
	msg := fmt.Sprintf("mcpwarden: MCP server %q could not be checked, so its tools stay unavailable. Run `mcpwarden check` in a terminal for the reason.", name)
	return notice{SystemMessage: msg, HookSpecificOutput: &hookOutput{"SessionStart", msg + " Tell the user."}}
}

// serverName is our own label for the guarded server: its config directory name.
func serverName(p core.Paths) string {
	name := filepath.Base(filepath.Dir(p.Config))
	if !safeName.MatchString(name) {
		return "server"
	}
	return name
}

func emit(n notice) error { return json.NewEncoder(os.Stdout).Encode(n) }

// isTerminal: approval needs a person; an agent's Bash tool gets a pipe, not a terminal.
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// macNotify shows a macOS notification; only our server label and a count.
func macNotify(p core.Paths, changes int) {
	msg := fmt.Sprintf("MCP server %s changed (%d change(s)) and is quarantined until you review it.", serverName(p), changes)
	script := fmt.Sprintf("display notification %q with title %q", msg, "mcpwarden")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // never stall a re-list
	defer cancel()
	exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script).Run()
}
