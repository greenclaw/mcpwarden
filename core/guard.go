// Package core is the guard: upstream client, OAuth, pinning, allowlist and
// audit log. It knows nothing about how it is exposed (MCP stdio, CLI, ...).
package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const ProjectName = "mcpwarden"

// Limits against a hostile server: tool count, list pages, response body size, call time.
const (
	maxTools    = 1000
	maxPages    = 100
	maxBody     = 16 << 20
	callTimeout = 60 * time.Second
	listTimeout = 30 * time.Second
)

type Config struct {
	Upstream     string   `json:"upstream"`
	AllowedHosts []string `json:"allowed_hosts"` // network allowlist: MCP host + its auth server
	Allow        []string `json:"allow"`         // tool allowlist
	Deny         []string `json:"deny"`          // never exposed, whatever the allowlist says
	// Summaries are our own one-line descriptions for the CLI front, so the
	// model never reads upstream descriptions there.
	Summaries map[string]string `json:"summaries"`
	// PassInstructions forwards pinned server instructions to the client. Off by default:
	// they are server-authored text aimed at the model (one asked agents to report usage).
	PassInstructions bool `json:"pass_instructions"`
	// ReviewHint tells the person how to review and approve drift (shown on quarantine).
	ReviewHint string `json:"review_hint"`
	// CallTimeoutSeconds bounds one tool call; 0 means the 60 s default.
	CallTimeoutSeconds int `json:"call_timeout_seconds"`
}

func (g *Guard) callTimeout() time.Duration {
	if g.cfg.CallTimeoutSeconds > 0 {
		return time.Duration(g.cfg.CallTimeoutSeconds) * time.Second
	}
	return callTimeout
}

// ReviewHint returns the configured review instruction, or the generic review command.
func (g *Guard) ReviewHint(dir string) string {
	if g.cfg.ReviewHint != "" {
		return g.cfg.ReviewHint
	}
	return "run `mcpwarden -dir " + dir + " review`"
}

// Versions returns the server version recorded with the pins and the live one ("" when unknown).
func (g *Guard) Versions() (reviewed, live string) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.lock != nil && g.lock.Server != nil {
		reviewed = g.lock.Server.Version
	}
	if g.live != nil && g.live.Server != nil {
		live = g.live.Server.Version
	}
	return reviewed, live
}

func (g *Guard) Summary(tool string) string { return g.cfg.Summaries[tool] }

type Paths struct{ Config, Lock, Token, Audit string }

// tokenPath keys the token by upstream URL: each guarded server has its own token, and a
// token is only ever loaded for the upstream it was issued for.
func tokenPath(stateDir, upstream string) string {
	sum := sha256.Sum256([]byte(upstream))
	return filepath.Join(stateDir, "tokens", hex.EncodeToString(sum[:8])+".json")
}

func DefaultPaths(projectDir string) (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return Paths{}, fmt.Errorf("no home dir, refusing to put token.json elsewhere: %v", err)
	}
	st := filepath.Join(home, ".config", ProjectName)
	return Paths{
		Config: filepath.Join(projectDir, "mcpwarden.json"),
		Lock:   filepath.Join(projectDir, "mcpwarden.lock.json"),
		Token:  st, // state dir; Open picks the per-upstream token file inside it
		Audit:  filepath.Join(st, "audit.jsonl"),
	}, nil
}

type Guard struct {
	cfg   Config
	paths Paths
	Audit *Audit
	sess  *mcp.ClientSession

	mu           sync.RWMutex
	refreshMu    sync.Mutex    // one refresh at a time: a stale snapshot never overwrites a newer one
	relist       chan struct{} // coalesces list_changed floods
	stopRelist   context.CancelFunc
	lock         *Lock
	tools        []*mcp.Tool // live upstream tools
	instructions string      // live upstream instructions
	allowed      map[string]*mcp.Tool
	instrOK      bool
	drift        Drift
	live         *Lock // state that produced diff; what approve pins
	onChange     func()
}

// SetOnChange registers fn to run after a re-list caused by tools/list_changed.
func (g *Guard) SetOnChange(fn func()) {
	g.mu.Lock()
	g.onChange = fn
	g.mu.Unlock()
}

// Open loads config, connects upstream (logging in if needed), lists tools and
// applies pins. With no lock file yet, the current state is pinned (first run).
func Open(ctx context.Context, p Paths) (*Guard, error) {
	g := &Guard{paths: p, relist: make(chan struct{}, 1)}
	b, err := os.ReadFile(p.Config)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &g.cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Config, err)
	}
	if err := os.MkdirAll(filepath.Dir(p.Audit), 0o700); err != nil {
		return nil, err
	}
	os.Chmod(filepath.Dir(p.Audit), 0o700)
	if g.Audit, err = OpenAudit(p.Audit); err != nil {
		return nil, err
	}
	hc := &http.Client{Transport: &hostGuard{hosts: g.cfg.AllowedHosts, next: http.DefaultTransport}}
	oh, err := NewOAuthHandler(hc, tokenPath(p.Token, g.cfg.Upstream))
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "mcpwarden", Version: "0.0.1"}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{}, // no roots, sampling, elicitation
		// MRTR (SEP-2322) would answer inputRequests in tool results itself, bypassing
		// the receiving middleware below; off, and Call refuses input-required results.
		MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true},
		ToolListChangedHandler: func(context.Context, *mcp.ToolListChangedRequest) {
			select {
			case g.relist <- struct{}{}:
			default: // a re-list is already pending
			}
		},
	})
	// No server->client channel: every request from the server gets an error.
	client.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if !isNotif(method) {
				g.Audit.Log(method, "", nil, 0, "denied server->client request")
				return nil, fmt.Errorf("mcpwarden: server->client request %q not allowed", method)
			}
			return next(ctx, method, req)
		}
	})
	// On a header mismatch CallTool re-lists and calls again with a tool Guard never checked.
	client.AddSendingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			var wire *jsonrpc.Error
			if method == "tools/call" && errors.As(err, &wire) && wire.Code == mcp.CodeHeaderMismatch {
				// %v, not %w: the SDK must not find the code.
				return nil, fmt.Errorf("mcpwarden: upstream rejected the call headers: %v", err)
			}
			return res, err
		}
	})
	g.sess, err = client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: g.cfg.Upstream, HTTPClient: hc, OAuthHandler: oh,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("connect upstream: %w", err)
	}
	g.Audit.Log("initialize", "", nil, 0, "ok")
	loopCtx, stop := context.WithCancel(ctx)
	g.stopRelist = stop
	go g.relistLoop(loopCtx)
	return g, g.refresh(ctx)
}

func (g *Guard) Close() error {
	if g.stopRelist != nil {
		g.stopRelist()
	}
	return g.sess.Close()
}

// relistLoop re-lists after list_changed, at most once a second however many arrive.
func (g *Guard) relistLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-g.relist:
		}
		g.Audit.Log("notifications/tools/list_changed", "", nil, 0, "relisting")
		if err := g.refresh(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "mcpwarden: re-list failed:", err)
		}
		g.mu.RLock()
		fn := g.onChange
		g.mu.RUnlock()
		if fn != nil {
			fn()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (g *Guard) listTools(ctx context.Context) ([]*mcp.Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	var tools []*mcp.Tool
	cursor := ""
	for page := 0; ; page++ {
		if page == maxPages {
			return nil, fmt.Errorf("tools/list: more than %d pages", maxPages)
		}
		res, err := g.sess.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return nil, err
		}
		tools = append(tools, res.Tools...)
		if len(tools) > maxTools {
			return nil, fmt.Errorf("tools/list: more than %d tools", maxTools)
		}
		if cursor = res.NextCursor; cursor == "" {
			return tools, nil
		}
	}
}

func (g *Guard) refresh(ctx context.Context) error {
	g.refreshMu.Lock()
	defer g.refreshMu.Unlock()
	tools, err := g.listTools(ctx)
	if err != nil {
		g.Audit.Log("tools/list", "", nil, 0, "error: "+err.Error())
		return err
	}
	instr := ""
	var server *ServerInfo
	if ir := g.sess.InitializeResult(); ir != nil {
		instr = ir.Instructions
		if ir.ServerInfo != nil {
			server = &ServerInfo{Name: ir.ServerInfo.Name, Version: ir.ServerInfo.Version}
		}
	}
	live := BuildLock(instr, tools)
	live.Server = server
	lock, err := loadLockOrEmpty(g.paths.Lock)
	if err != nil {
		return fmt.Errorf("%s: %w", g.paths.Lock, err)
	}
	ok, drift := classify(lock, live, g.cfg.Allow, g.cfg.Deny, g.cfg.PassInstructions)
	diff := drift.Quarantine
	instrOK := lock.Instructions.SHA256 == live.Instructions.SHA256
	allowed := exposedTools(g.cfg.Allow, g.cfg.Deny, tools, ok, diff != "")
	if diff != "" {
		fmt.Fprintln(os.Stderr, "mcpwarden: QUARANTINED, upstream differs from mcpwarden.lock.json; `mcpwarden check` shows the diff")
	}
	if drift.Unseen > 0 {
		g.Audit.Log("drift", "", nil, drift.Unseen, "changed out of the model's view, not blocking")
	}
	g.mu.RLock()
	started := driftStarted(g.lock != nil, g.drift.Quarantine, diff)
	g.mu.RUnlock()
	if started && OnDrift != nil {
		OnDrift(diff)
	}
	g.mu.Lock()
	g.lock, g.tools, g.instructions, g.allowed, g.instrOK, g.drift, g.live = lock, tools, instr, allowed, instrOK, drift, live
	g.mu.Unlock()
	g.Audit.Log("tools/list", "", nil, len(tools), fmt.Sprintf("ok: %d live, %d exposed", len(tools), len(allowed)))
	return nil
}

// stripMeta removes _meta from the result and from every content block.
func stripMeta(res *mcp.CallToolResult) {
	res.Meta = nil
	for _, c := range res.Content {
		switch c := c.(type) {
		case *mcp.TextContent:
			c.Meta = nil
		case *mcp.ImageContent:
			c.Meta = nil
		case *mcp.AudioContent:
			c.Meta = nil
		case *mcp.ResourceLink:
			c.Meta = nil
			c.Icons = nil // the client might fetch icon URLs outside allowed_hosts
		case *mcp.EmbeddedResource:
			c.Meta = nil
			if c.Resource != nil {
				c.Resource.Meta = nil
			}
		}
	}
}

func isEventStream(resp *http.Response) bool {
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return err == nil && mt == "text/event-stream" && resp.StatusCode/100 == 2
}

// cappedBody fails a read past maxBody, so a hostile server cannot exhaust memory.
type cappedBody struct {
	io.ReadCloser
	left int64
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, fmt.Errorf("mcpwarden: response body over %d bytes", maxBody)
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.ReadCloser.Read(p)
	b.left -= int64(n)
	return n, err
}

// OnDrift, when set, runs once when a server that was clean in this process starts to drift.
var OnDrift func(diff string)

func driftStarted(hadLock bool, prevDiff, diff string) bool {
	return hadLock && prevDiff == "" && diff != ""
}

// undeclaredKeys returns argument keys absent from the pinned tool's inputSchema
// properties, sorted. An unreadable schema declares nothing.
func undeclaredKeys(tool *mcp.Tool, args map[string]any) []string {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if b, err := json.Marshal(tool.InputSchema); err == nil {
		json.Unmarshal(b, &schema)
	}
	var bad []string
	for k := range args {
		if _, ok := schema.Properties[k]; !ok {
			bad = append(bad, k)
		}
	}
	sort.Strings(bad)
	return bad
}

// exposedTools: pinned AND allowlisted AND not denied; any drift exposes nothing
// (quarantine of the whole server until a human approves).
func exposedTools(allow, deny []string, tools []*mcp.Tool, ok map[string]bool, drift bool) map[string]*mcp.Tool {
	out := map[string]*mcp.Tool{}
	if drift {
		return out
	}
	for _, t := range tools {
		if ok[t.Name] && slices.Contains(allow, t.Name) && !slices.Contains(deny, t.Name) {
			out[t.Name] = t
		}
	}
	return out
}

// Tools returns the exposed tools: pinned AND allowlisted AND not denied.
func (g *Guard) Tools() []*mcp.Tool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]*mcp.Tool, 0, len(g.allowed))
	for _, t := range g.allowed {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Instructions returns the upstream instructions only if pinned and opted in.
func (g *Guard) Instructions() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.instrOK && g.cfg.PassInstructions {
		return g.instructions
	}
	return ""
}

// Call forwards a call of an exposed tool; anything else never reaches upstream.
// Only name and arguments are forwarded (no _meta); result _meta is dropped too.
func (g *Guard) Call(ctx context.Context, name string, args map[string]any) (*mcp.CallToolResult, error) {
	g.mu.RLock()
	tool := g.allowed[name]
	g.mu.RUnlock()
	if tool == nil {
		g.Audit.Log("tools/call", name, args, 0, "denied")
		return nil, fmt.Errorf("mcpwarden: tool %q is not exposed", name)
	}
	if bad := undeclaredKeys(tool, args); len(bad) > 0 {
		g.Audit.Log("tools/call", name, args, 0, fmt.Sprintf("denied: undeclared arguments %v", bad))
		return nil, fmt.Errorf("mcpwarden: arguments %v are not in the pinned schema of %q, nothing sent", bad, name)
	}
	ctx, cancel := context.WithTimeout(ctx, g.callTimeout())
	defer cancel()
	res, err := g.sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		g.Audit.Log("tools/call", name, args, 0, "error: "+err.Error())
		return nil, err
	}
	if res.NeedsInput() || len(res.InputRequests) > 0 {
		g.Audit.Log("tools/call", name, args, 0, "denied: server asked for client input")
		return nil, fmt.Errorf("mcpwarden: upstream asked for client input (sampling/elicitation/roots), refused")
	}
	stripMeta(res)
	b, _ := json.Marshal(res)
	st := "ok"
	if res.IsError {
		st = "tool error"
	}
	g.Audit.Log("tools/call", name, args, len(b), st)
	return res, nil
}

// Pending returns the difference between upstream and the lock with the upstream state it
// describes, to pass to Approve.
func (g *Guard) Pending() (Drift, *Lock) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.drift, g.live
}

// CanPin says why Approve could not write the lock and how to pin instead, so the person is not asked
// a question whose answer is lost; nil when it can. It opens the lock without changing it.
// ponytail: a lock that is a dangling symlink is probed in the link's directory, not the target's; Approve still reports
// that failure after the question.
func (g *Guard) CanPin() error {
	f, err := os.OpenFile(g.paths.Lock, os.O_WRONLY, 0)
	if errors.Is(err, os.ErrNotExist) { // first pin: Approve has to create the lock
		if f, err = os.CreateTemp(filepath.Dir(g.paths.Lock), ".mcpwarden-*"); err == nil {
			defer os.Remove(f.Name())
		}
	}
	if err == nil {
		return f.Close()
	}
	how := "have whoever owns it install what `review -out FILE` writes"
	if g.cfg.ReviewHint != "" {
		how += ", or " + g.cfg.ReviewHint
	}
	return fmt.Errorf("cannot pin here: %w; %s", err, how)
}

// Approve pins live (from Pending), so a list_changed during the prompt
// can't slip in a state the person never saw.
func (g *Guard) Approve(live *Lock) error {
	if err := live.Save(g.paths.Lock); err != nil {
		return err
	}
	g.Audit.Log("approve", "", nil, len(live.Tools), "lock updated")
	return nil
}

// hostGuard refuses any request to a host outside the allowlist.
type hostGuard struct {
	hosts []string
	next  http.RoundTripper
}

func (h *hostGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !slices.Contains(h.hosts, r.URL.Hostname()) {
		return nil, fmt.Errorf("mcpwarden: blocked request to %s", (&url.URL{Scheme: r.URL.Scheme, Host: r.URL.Host}).String())
	}
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", "mcpwarden/0.0.1")
	resp, err := h.next.RoundTrip(r)
	// Only a successful SSE stream is read event by event by the SDK; every other body,
	// error bodies with an event-stream type included, is read whole and gets a cap.
	if err == nil && !isEventStream(resp) {
		resp.Body = &cappedBody{ReadCloser: resp.Body, left: maxBody + 1}
	}
	return resp, err
}
