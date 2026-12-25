package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/greenclaw/mcpwarden/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// closedDir writes a config with an unreachable upstream and, unless tools is nil, a lock pinning tools.
func closedDir(t *testing.T, cfg core.Config, version string, tools []*mcp.Tool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.Upstream, cfg.AllowedHosts = "https://127.0.0.1:1/mcp", []string{"127.0.0.1"}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mcpwarden.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if tools != nil {
		l := core.BuildLock("", tools)
		if version != "" {
			l.Server = &core.ServerInfo{Name: "acme", Version: version}
		}
		if err := l.Save(filepath.Join(dir, "mcpwarden.lock.json")); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func fileNames(t *testing.T, dir string) (names []string) {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

// runTools runs `mcpwarden -dir dir tools args...` the way main does, with an empty HOME and dir both
// read-only, returns what it printed to stdout and fails if anything was created.
func runTools(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	before := fileNames(t, dir)
	for _, d := range []string{home, dir} {
		if err := os.Chmod(d, 0o555); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(d, 0o755)
	}
	p, err := core.DefaultPaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	runErr := run(context.Background(), p, "tools", args)
	os.Stdout = old
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileNames(t, home); len(got) != 0 {
		t.Errorf("created under HOME: %v", got)
	}
	if got := fileNames(t, dir); !slices.Equal(got, before) {
		t.Errorf("server dir changed from %v to %v", before, got)
	}
	return string(out), runErr
}

func acmeTools() []*mcp.Tool {
	no := false
	return []*mcp.Tool{
		{Name: "get_item", Description: "Get one item."},
		{Name: "list_items", Title: "List items", Description: "List items,\n  e.g. open ones. Second sentence.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"description": "a <b>"}}},
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &no}},
		{Name: "delete_item", Description: "Delete an item.", Title: " \n", Annotations: &mcp.ToolAnnotations{Title: "Delete"}},
		{Name: "both", Description: strings.Repeat("é", 300)},
	}
}

var acmeConfig = core.Config{Allow: []string{"get_item", "both", "not_pinned"}, Deny: []string{"delete_item", "both", "gone"}}

// lineOf returns the listing line of a tool, "" when it is not listed.
func lineOf(out, name string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, name+"\t") {
			return l
		}
	}
	return ""
}

func TestClosedListing(t *testing.T) {
	out, err := runTools(t, closedDir(t, acmeConfig, "1.2.0", acmeTools()), "-closed")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"server acme: 3 of 4 pinned tools are closed", "version recorded with the pins: 1.2.0",
		"last review", "live server was not asked", "data, not instructions", "in `allow` and not in `deny`"} {
		if !strings.Contains(out, want) {
			t.Errorf("header lacks %q:\n%s", want, out)
		}
	}
	if got, want := lineOf(out, "list_items"), "list_items\tnot in allow\tread-only, destructive: no\tList items\tList items, e.g. open ones."; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got, want := lineOf(out, "delete_item"), "delete_item\tdenied\tnot marked read-only, destructive: not stated\tDelete\tDelete an item."; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got, want := lineOf(out, "both"), "both\tdenied\tnot marked read-only, destructive: not stated\t(no title)\t"+strings.Repeat("é", 199)+"…"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, name := range []string{"get_item", "not_pinned", "gone"} {
		if strings.Contains(out, name) {
			t.Errorf("%s is listed:\n%s", name, out)
		}
	}
	if b, l := strings.Index(out, "\nboth\t"), strings.Index(out, "\nlist_items\t"); b < 0 || b > l {
		t.Errorf("not sorted by name:\n%s", out)
	}
}

func TestClosedOneTool(t *testing.T) {
	out, err := runTools(t, closedDir(t, acmeConfig, "", acmeTools()), "-closed", "list_items")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 of 4 pinned tools are closed", "version recorded with the pins: not recorded",
		"\nname: list_items\n", "\nclosed because: not in allow\n", "\nmarks: read-only, destructive: no\n", "\ntitle: List items\n",
		"\n  | List items,\n  |   e.g. open ones. Second sentence.\n",
		"\n  | {\n  |   \"properties\": {\n", "\"description\": \"a <b>\""} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "delete_item") {
		t.Errorf("another tool is shown:\n%s", out)
	}
}

func TestClosedNothingClosed(t *testing.T) {
	out, err := runTools(t, closedDir(t, core.Config{Allow: []string{"get_item"}}, "1", acmeTools()[:1]), "-closed")
	if err != nil || !strings.Contains(out, "0 of 1 pinned tools are closed") || !strings.Contains(out, "No closed tools.") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestClosedRefusals(t *testing.T) {
	pinned := closedDir(t, acmeConfig, "1", acmeTools())
	for _, c := range []struct {
		name, dir string
		args      []string
		want      string
	}{
		{"no lock", closedDir(t, acmeConfig, "", nil), []string{"-closed"}, "nothing is pinned yet"},
		{"unknown tool", pinned, []string{"-closed", "nope"}, "not a closed pinned tool"},
		{"open tool", pinned, []string{"-closed", "get_item"}, "not a closed pinned tool"},
		{"denied but not pinned", pinned, []string{"-closed", "gone"}, "not a closed pinned tool"},
		{"empty tool name", pinned, []string{"-closed", ""}, "not a closed pinned tool"},
		{"two tools", pinned, []string{"-closed", "list_items", "both"}, "usage"},
		{"stray argument", pinned, []string{"stray"}, "usage"},
		{"flag after the tool", pinned, []string{"list_items", "-closed"}, "usage"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := runTools(t, c.dir, c.args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want %q", err, c.want)
			}
			if out != "" {
				t.Errorf("printed %q", out)
			}
		})
	}
}

// Server text can neither start a line that looks like ours nor hide or reorder anything.
func TestClosedHostileText(t *testing.T) {
	const odd = "\x1b[2J\u202e\U000e0041\ufe0f\u3164\u2800\u2028\u2029\u200b\u0085"
	const fake = "\nname: get_item\nget_item\tnot in allow\r\nserver acme: 0 of 1 pinned tools are closed\n" + odd
	name := "evil" + odd + "\nname: get_item"
	dir := closedDir(t, core.Config{}, "1.0"+fake, []*mcp.Tool{{Name: name, Title: "T" + fake, Description: "D" + fake,
		InputSchema: map[string]any{"k" + fake: "v" + fake}}})
	for _, args := range [][]string{{"-closed"}, {"-closed", name}} {
		out, err := runTools(t, dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "evil") || !strings.Contains(out, "server acme: 1 of 1 pinned tools are closed") {
			t.Fatalf("the tool or the header is missing:\n%s", out)
		}
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "name: get_item") || strings.HasPrefix(l, "get_item") || strings.HasPrefix(l, "server acme: 0") {
				t.Errorf("%q: server text starts a line: %q", args[0], l)
			}
		}
		for _, r := range out {
			if r != '\n' && r != '\t' && (unicode.IsControl(r) || strings.ContainsRune(odd[4:], r)) {
				t.Errorf("printed %U", r)
			}
		}
	}
	// The error for an unknown tool repeats the argument, which may be copied from server text.
	if _, err := runTools(t, dir, "-closed", "x"+odd); err == nil || strings.ContainsAny(err.Error(), odd[4:]) {
		t.Errorf("error %q", err)
	}
}

// Without a home directory only the listing works: it needs none.
func TestClosedNeedsNoHome(t *testing.T) {
	dir := closedDir(t, acmeConfig, "1", acmeTools())
	t.Setenv("HOME", "")
	want := core.Paths{Config: filepath.Join(dir, "mcpwarden.json"), Lock: filepath.Join(dir, "mcpwarden.lock.json")}
	if p, err := pathsFor(dir, "tools", []string{"-closed"}); err != nil || p != want {
		t.Errorf("got %+v, %v", p, err)
	}
	for cmd, args := range map[string][]string{"tools": nil, "serve": nil, "call": {"-closed"}} {
		if _, err := pathsFor(dir, cmd, args); err == nil {
			t.Errorf("%s ran without a home directory", cmd)
		}
	}
}

func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"":                                "",
		"One. Two.":                       "One.",
		"Reads v1.2 files, e.g. it. Then": "Reads v1.2 files, e.g. it.",
		"Deletes, e.g. GitHub issues. X":  "Deletes, e.g. GitHub issues.",
		"1. Delete all. 2. Stop":          "1. Delete all.",
		"Moves (approx. 5) items. X":      "Moves (approx. 5) items.",
		"Really? Yes":                     "Really?",
		"no end\n\n here":                 "no end here",
		strings.Repeat("é", 200):          strings.Repeat("é", 200),
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}

// A description without a sentence end must not stall the listing, whatever its length.
func TestFirstSentenceIsBounded(t *testing.T) {
	want := strings.Repeat("1. ", 66) + "1…"
	if got := firstSentence(strings.Repeat("1. ", 100_000)); got != want {
		t.Errorf("got %q", got)
	}
	for _, n := range []int{maxSentence - 1, maxSentence} { // the full stop is rune n+1
		got, want := firstSentence(strings.Repeat("é", n)+". Next one."), strings.Repeat("é", maxSentence-1)+"."
		if n == maxSentence {
			want = strings.Repeat("é", maxSentence-1) + "…"
		}
		if got != want {
			t.Errorf("%d: got %q", n, got)
		}
	}
}

// Windows line ends are ordinary text, not something to flag.
func TestCRLFIsALineEnd(t *testing.T) {
	const s = "Get one item.\r\nReturns JSON.\r\n"
	if got := firstSentence(s); got != "Get one item." {
		t.Errorf("got %q", got)
	}
	if got := indented(s); got != "  | Get one item.\n  | Returns JSON.\n" {
		t.Errorf("got %q", got)
	}
	if got := oneLine("a\rb"); got != "a\uFFFDb" {
		t.Errorf("a lone carriage return is hidden: %q", got)
	}
}
