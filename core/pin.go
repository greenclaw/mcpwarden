package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Canonical re-encodes v as JSON with sorted keys and no HTML escaping.
// encoding/json already sorts map keys and formats float64 per ES6, which is
// what RFC 8785 asks for. ponytail: U+2028/2029 get escaped (RFC 8785 doesn't); irrelevant for hashing stability.
func Canonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(generic); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func hashOf(v any) (string, json.RawMessage) {
	c, err := Canonical(v)
	if err != nil {
		panic(err) // values come from json.Unmarshal; re-encoding cannot fail
	}
	s := sha256.Sum256(c)
	return hex.EncodeToString(s[:]), c
}

type LockEntry struct {
	SHA256 string          `json:"sha256"`
	Object json.RawMessage `json:"object"` // kept for field-level diffs
}

// ServerInfo is what the server said about itself when the lock was made; shown, not compared.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Lock struct {
	Server       *ServerInfo          `json:"server,omitempty"`
	Instructions LockEntry            `json:"instructions"`
	Tools        map[string]LockEntry `json:"tools"`
	dups         []string             // names the server listed more than once
	missing      bool                 // no lock file: nothing was ever reviewed
}

func BuildLock(instructions string, tools []*mcp.Tool) *Lock {
	l := &Lock{Tools: map[string]LockEntry{}}
	h, c := hashOf(instructions)
	l.Instructions = LockEntry{h, c}
	for _, t := range tools {
		if _, seen := l.Tools[t.Name]; seen {
			l.dups = append(l.dups, t.Name)
		}
		h, c := hashOf(t)
		l.Tools[t.Name] = LockEntry{h, c}
	}
	return l
}

// loadLockOrEmpty treats a missing lock as an empty, unreviewed one: classify quarantines
// the server until the first review. Nothing is ever pinned implicitly.
func loadLockOrEmpty(path string) (*Lock, error) {
	l, err := LoadLock(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Lock{Tools: map[string]LockEntry{}, Instructions: LockEntry{Object: json.RawMessage("null")}, missing: true}, nil
	}
	return l, err
}

func LoadLock(path string) (*Lock, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var l Lock
	return &l, json.Unmarshal(b, &l)
}

func (l *Lock) Save(path string) error {
	_, err := l.SaveSum(path)
	return err
}

// SaveSum writes the lock and returns the sha256 of the bytes written, not of a re-read file:
// a caller holding the sum can tell when someone replaced the file after the write.
func (l *Lock) SaveSum(path string) (string, error) {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// change is one difference between the lock and upstream.
type change struct {
	name  string
	instr bool
	text  string
}

func (l *Lock) changes(live *Lock) (okTools map[string]bool, okInstr bool, out []change) {
	okTools = map[string]bool{}
	names := map[string]bool{}
	for n := range l.Tools {
		names[n] = true
	}
	for n := range live.Tools {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		old, inLock := l.Tools[n]
		cur, inLive := live.Tools[n]
		switch {
		case !inLock:
			out = append(out, change{n, false, fmt.Sprintf("+ tool %q is NEW (withheld)\n%s", n, fieldList(cur.Object))})
		case !inLive:
			out = append(out, change{n, false, fmt.Sprintf("- tool %q was REMOVED upstream\n", n)})
		case old.SHA256 == cur.SHA256:
			okTools[n] = true
		default:
			out = append(out, change{n, false, fmt.Sprintf("~ tool %q CHANGED (withheld)\n%s", n, fieldDiff(old.Object, cur.Object))})
		}
	}
	for _, n := range live.dups {
		delete(okTools, n)
		out = append(out, change{n, false, fmt.Sprintf("~ tool %q DUPLICATED (withheld)\n", n)})
	}
	okInstr = l.Instructions.SHA256 == live.Instructions.SHA256
	if !okInstr {
		out = append(out, change{"", true, "~ server instructions CHANGED (withheld)\n" + fieldDiff(
			json.RawMessage(`{"instructions":`+string(l.Instructions.Object)+`}`),
			json.RawMessage(`{"instructions":`+string(live.Instructions.Object)+`}`))})
	}
	return okTools, okInstr, out
}

// Check compares the live state against the pinned lock: returns the set of
// tool names whose hash matches, whether instructions match, and a human diff.
func (l *Lock) Check(live *Lock) (okTools map[string]bool, okInstr bool, diff string) {
	okTools, okInstr, cs := l.changes(live)
	var d strings.Builder
	for _, c := range cs {
		d.WriteString(c.text)
	}
	return okTools, okInstr, d.String()
}

// Drift is the difference between the lock and upstream, split by what the model can see.
// Quarantine: a change to, removal or duplicate of an exposable tool (allowlisted, not denied),
// instructions when they are passed, or anything at all when no lock exists. OnPin: new tools
// under an exposable name; not blocking, but pinning shows them to the model. Info: the rest,
// which the model never sees. Unseen counts the OnPin and Info changes.
type Drift struct {
	Quarantine, OnPin, Info string
	Unseen                  int
}

func classify(pinned, live *Lock, allow, deny []string, passInstructions bool) (map[string]bool, Drift) {
	ok, _, cs := pinned.changes(live)
	var q, onPin, info strings.Builder
	var d Drift
	for _, c := range cs {
		_, wasPinned := pinned.Tools[c.name]
		exposable := !c.instr && slices.Contains(allow, c.name) && !slices.Contains(deny, c.name)
		switch {
		case pinned.missing, c.instr && passInstructions, exposable && wasPinned:
			q.WriteString(c.text)
		case exposable:
			onPin.WriteString(c.text)
			d.Unseen++
		default:
			info.WriteString(c.text)
			d.Unseen++
		}
	}
	d.Quarantine, d.OnPin, d.Info = q.String(), onPin.String(), info.String()
	return ok, d
}
