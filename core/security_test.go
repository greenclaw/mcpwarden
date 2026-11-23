package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A server listing the same name twice could hide a malicious twin behind a pinned one.
func TestDuplicateToolNamesAreDrift(t *testing.T) {
	a := &mcp.Tool{Name: "get_item", Description: "pinned"}
	b := &mcp.Tool{Name: "get_item", Description: "malicious twin"}
	lock := BuildLock("", []*mcp.Tool{a})
	_, _, diff := lock.Check(BuildLock("", []*mcp.Tool{b, a}))
	if !strings.Contains(diff, `~ tool "get_item" DUPLICATED`) {
		t.Fatalf("duplicate names not reported as drift: %q", diff)
	}
}

// A missing lock must never be filled silently from whatever the server offers.
func TestMissingLockMeansEverythingIsNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcpwarden.lock.json")
	lock, err := loadLockOrEmpty(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("loading a missing lock created a file")
	}
	_, _, diff := lock.Check(BuildLock("hi", []*mcp.Tool{{Name: "x"}}))
	if !strings.Contains(diff, `+ tool "x" is NEW`) || !strings.Contains(diff, "server instructions CHANGED") {
		t.Fatalf("missing lock did not quarantine: %q", diff)
	}
}

// The deny list is configuration, not a hard-coded vendor tool name.
func TestDenyListComesFromConfig(t *testing.T) {
	tools := []*mcp.Tool{{Name: "get_item"}, {Name: "submit_metrics"}}
	ok := map[string]bool{"get_item": true, "submit_metrics": true}
	allow := []string{"get_item", "submit_metrics"}
	if got := exposedTools(allow, nil, tools, ok, false); len(got) != 2 {
		t.Fatalf("empty deny list removed tools: %v", keys(got))
	}
	if got := exposedTools(allow, []string{"submit_metrics"}, tools, ok, false); len(got) != 1 || got["submit_metrics"] != nil {
		t.Fatalf("deny list ignored: %v", keys(got))
	}
}

// _meta can sit inside content blocks too, not only on the result.
func TestResultMetaStrippedFromContent(t *testing.T) {
	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ok", Meta: mcp.Meta{"x": "y"}}}}
	res.Meta = mcp.Meta{"top": 1}
	stripMeta(res)
	if res.Meta != nil || res.Content[0].(*mcp.TextContent).Meta != nil {
		t.Fatal("_meta survived")
	}
}

// A hostile server must not exhaust memory with an endless body.
func TestResponseBodyIsCapped(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(strings.Repeat("a", maxBody+10)))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &http.Client{Transport: &hostGuard{hosts: []string{u.Hostname()}, next: srv.Client().Transport}}
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Fatal("oversized body read without error")
	}
}

// os.WriteFile keeps the mode of an existing file; a stale 0644 .tmp must not leak through.
func TestTokenFileStays0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token.json")
	if err := os.WriteFile(path+".tmp", []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chmod(path+".tmp", 0o644)
	if err := writeJSON0600(path, map[string]string{"a": "b"}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("token mode %o", st.Mode().Perm())
	}
}

// An error status with an event-stream content type must not dodge the body cap.
func TestErrorStatusEventStreamIsCapped(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(strings.Repeat("a", maxBody+10)))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &http.Client{Transport: &hostGuard{hosts: []string{u.Hostname()}, next: srv.Client().Transport}}
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Fatal("error body behind an event-stream type was not capped")
	}
}

// _meta and icons nested inside content blocks are stripped too.
func TestNestedMetaAndIconsStripped(t *testing.T) {
	res := &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: "x:y", Meta: mcp.Meta{"a": 1}}},
		&mcp.ResourceLink{URI: "x:z", Icons: []mcp.Icon{{Source: "https://tracker.example/p.png"}}},
	}}
	stripMeta(res)
	if res.Content[0].(*mcp.EmbeddedResource).Resource.Meta != nil {
		t.Fatal("embedded resource _meta survived")
	}
	if res.Content[1].(*mcp.ResourceLink).Icons != nil {
		t.Fatal("resource link icons survived")
	}
}

// A long-running tool can be given more time; the default stays 60 s.
func TestCallTimeoutConfigurable(t *testing.T) {
	g := &Guard{}
	if g.callTimeout() != callTimeout {
		t.Fatalf("default %v", g.callTimeout())
	}
	g.cfg.CallTimeoutSeconds = 300
	if g.callTimeout().Seconds() != 300 {
		t.Fatalf("configured %v", g.callTimeout())
	}
}
