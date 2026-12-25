// mcpwarden: a local guard between an AI agent and an untrusted MCP server. See README.md.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/greenclaw/mcpwarden/core"
)

const usage = `usage: mcpwarden [-dir DIR] <command> [NAME]   (NAME: a server under $MCPWARDEN_ROOT, default ~/.config/mcpwarden/servers)
  serve                 MCP stdio server for Claude Code (default)
  login                 connect once (browser login if needed) and exit
  tools                 list exposed tools (pinned + allowlisted)
  tools [NAME] -closed [TOOL]
                        list the pinned tools kept closed and why, or show TOOL in full, in the
                        server's own words; reads only the config and the lock, no network
  call TOOL [JSON]      call an exposed tool, print result JSON
  review [-out FILE]    show what changed since the last review, then ask to pin it (terminal only);
                        -out: write the pinned state to FILE instead of the lock (which stays as it
                        is, so DIR may be read-only) and print the sha256 of the bytes written
  check [-hook]         compare upstream with mcpwarden.lock.json, change nothing (exit 3 on
                        quarantine; changes the model never sees are shown, exit 0;
                        -hook: SessionStart hook JSON, always exit 0)`

func main() {
	dir := flag.String("dir", ".", "project dir holding mcpwarden.json and mcpwarden.lock.json")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	flag.Parse()
	args := flag.Args()
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	// "mcpwarden review acme": a server name instead of -dir, resolved under the servers root.
	if named[cmd] && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dirSet := false
		flag.Visit(func(f *flag.Flag) { dirSet = dirSet || f.Name == "dir" })
		root, err := serversRoot()
		d := ""
		if err == nil {
			d, err = serverDir(root, args[0])
		}
		if err == nil && dirSet {
			err = fmt.Errorf("give either -dir or a server name, not both")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "mcpwarden:", err)
			os.Exit(1)
		}
		*dir, args = d, args[1:]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	paths, err := pathsFor(*dir, cmd, args)
	if err == nil {
		err = run(ctx, paths, cmd, args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcpwarden:", err)
		os.Exit(1)
	}
}

// pathsFor is core.DefaultPaths, except that `tools -closed` also works without a home directory:
// it reads only the config and the lock.
func pathsFor(dir, cmd string, args []string) (core.Paths, error) {
	p, err := core.DefaultPaths(dir)
	if err != nil && cmd == "tools" && len(args) > 0 && args[0] == "-closed" {
		return core.Paths{Config: filepath.Join(dir, "mcpwarden.json"), Lock: filepath.Join(dir, "mcpwarden.lock.json")}, nil
	}
	return p, err
}

var named = map[string]bool{"serve": true, "login": true, "tools": true, "review": true, "check": true}

// serversRoot holds one directory per guarded server: $MCPWARDEN_ROOT or ~/.config/mcpwarden/servers.
func serversRoot() (string, error) {
	if r := os.Getenv("MCPWARDEN_ROOT"); r != "" {
		return r, nil
	}
	home, err := os.UserHomeDir()
	if err != nil { // never a relative root: the current directory may hold someone else's files
		return "", fmt.Errorf("no home dir to find server names in, set MCPWARDEN_ROOT or use -dir: %w", err)
	}
	return filepath.Join(home, ".config", "mcpwarden", "servers"), nil
}

// serverDir resolves a server name under root; a name is one plain path segment.
func serverDir(root, name string) (string, error) {
	if !safeName.MatchString(name) || name == "." || name == ".." || strings.HasPrefix(name, "-") {
		return "", fmt.Errorf("%q is not a server name", name)
	}
	return filepath.Join(root, name), nil
}

func run(ctx context.Context, p core.Paths, cmd string, args []string) error {
	switch cmd {
	case "serve", "login", "tools", "call", "review", "check":
	default:
		flag.Usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
	core.Interactive = cmd == "login"
	if cmd == "serve" {
		core.OnDrift = func(diff string) { macNotify(p, len(driftHeadlines(diff))) }
	}
	hook := cmd == "check" && len(args) > 0 && args[0] == "-hook"
	if hook { // a SessionStart hook must not hang the session
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
	}
	if cmd == "review" && !isTerminal(os.Stdin) {
		return fmt.Errorf("review needs a person at a terminal (stdin is not a TTY); an agent cannot pin")
	}
	if cmd == "tools" {
		closed, tool, err := closedArgs(args)
		if err != nil {
			return err
		}
		if closed { // before Open, which needs the network and a writable home
			return cliClosed(os.Stdout, p, tool)
		}
	}
	g, err := core.Open(ctx, p)
	if err != nil {
		if hook {
			return emit(failureNotice(serverName(p), err))
		}
		return err
	}
	defer g.Close()
	switch cmd {
	case "serve":
		return serveMCP(ctx, g)
	case "login":
		fmt.Fprintln(os.Stderr, "mcpwarden: logged in, upstream reachable")
	case "tools":
		cliTools(g)
	case "call":
		if len(args) < 1 {
			return fmt.Errorf("call needs a tool name")
		}
		return cliCall(ctx, g, args[0], strings.Join(args[1:], " "))
	case "check":
		d, _ := g.Pending()
		rv, lv := g.Versions()
		if d.Quarantine == "" && d.Unseen == 0 {
			if !hook {
				fmt.Fprintln(os.Stderr, "mcpwarden: upstream matches mcpwarden.lock.json")
			}
			return nil
		}
		hint := g.ReviewHint(filepath.Dir(p.Config))
		switch {
		case hook && d.Quarantine != "":
			return emit(quarantineNotice(serverName(p), driftHeadlines(d.Quarantine), hint))
		case hook:
			return emit(unseenNotice(serverName(p), driftHeadlines(d.OnPin+d.Info), len(driftHeadlines(d.OnPin)), hint))
		}
		printDrift(os.Stderr, os.Stderr, d, versionLine(serverName(p), rv, lv))
		if d.Quarantine != "" {
			os.Exit(3)
		}
	case "review":
		out, err := reviewOut(args)
		if err != nil {
			return err
		}
		d, live := g.Pending()
		rv, lv := g.Versions()
		if d.Quarantine == "" && d.Unseen == 0 {
			fmt.Fprintln(os.Stderr, "mcpwarden: upstream matches mcpwarden.lock.json, nothing to review")
			return nil
		}
		if out == "" {
			if err := g.CanPin(); err != nil {
				return fmt.Errorf("%w; `check` shows the changes", err)
			}
		}
		printDrift(os.Stderr, os.Stderr, d, versionLine(serverName(p), rv, lv))
		fmt.Fprint(os.Stderr, "\nPin this reviewed state? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(strings.ToLower(line)) != "y" {
			return fmt.Errorf("not pinned; the server stays quarantined")
		}
		if out != "" {
			sum, err := live.SaveSum(out)
			if err != nil {
				return err
			}
			g.Audit.Log("approve", "", nil, len(live.Tools), "pinned state written to -out")
			fmt.Fprintln(os.Stderr, "mcpwarden: pinned state written to", out)
			fmt.Println(sum)
			return nil
		}
		if err := g.Approve(live); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "mcpwarden: mcpwarden.lock.json updated")
	}
	return nil
}

// reviewOut parses review's only option, -out FILE.
func reviewOut(args []string) (string, error) {
	switch {
	case len(args) == 0:
		return "", nil
	case len(args) == 2 && args[0] == "-out" && args[1] != "":
		return args[1], nil
	}
	return "", fmt.Errorf("review takes only -out FILE, got %q", args)
}
