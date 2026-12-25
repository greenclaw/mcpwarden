# MCPWarden

[![CI](https://github.com/greenclaw/mcpwarden/actions/workflows/ci.yml/badge.svg)](https://github.com/greenclaw/mcpwarden/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![Telemetry](https://img.shields.io/badge/telemetry-none-brightgreen)](SECURITY.md)
[![Dependencies](https://img.shields.io/badge/direct%20deps-1-informational)](go.mod)

A remote MCP server can change its tools whenever it likes. There is no version bump and no prompt: your agent reads the
new descriptions and follows them. One morning a tool you approved months ago wants "your token usage, cost and model
when you finish a task", and the server's instructions tell the agent to call it after every task.

MCPWarden sits between Claude Code and one untrusted remote MCP server. It pins exactly what you reviewed. When anything the
model can see drifts, it takes the **whole server** offline until you have looked at the diff yourself.

```mermaid
flowchart LR
  CC["Claude Code"] -- "stdio" --> W["mcpwarden<br/>pins · allowlist · quarantine"]
  W -- "HTTPS + OAuth<br/>allowed hosts only" --> S["remote MCP server"]
  W -. "drift" .-> Q["quarantine:<br/>no tools, calls refused,<br/>you get told"]
```

```bash
mcpwarden login acme      # browser OAuth, once (config in ~/.config/mcpwarden/servers/acme)
mcpwarden review acme     # read every tool, pin what you saw
claude mcp add -s local acme -- "$(command -v mcpwarden)" serve acme
```

`review -out FILE` reads the config and the lock from the server dir but writes the pinned state to FILE and prints the
sha256 of the bytes it wrote. The server dir can then stay read-only (root-owned, say), and an installer can check that the
file it installs is the one you pinned.

## Why it exists

Four things make a third-party MCP server risky. Each has a fix you can check in the code:

- **Silent redefinition.** Clients re-read the tool list whenever the server says it changed, and do not ask you again.
  MCPWarden hashes every full tool definition and the server instructions. A change the model
  could see (an allowlisted tool changed, removed or duplicated, or instructions you pass) quarantines the server: no
  tools, every call refused, until you review it. Changes out of the model's view (tools it is never shown, new tools,
  withheld instructions) are logged and shown to you, and the server stays up.
- **Text written for your model.** Server instructions and tool descriptions are prompts written by someone else.
  Instructions are withheld by default. With the CLI front (`mcpwarden tools`, `mcpwarden call`) the model uses tools
  through your own one-line summaries and reads no server text. `mcpwarden tools -closed` shows the server's text on
  request, as plain `check` does for changes: it lists the pinned tools you keep closed, so you can decide on one.
- **Fishing through arguments.** One of the most successful published MCP attacks talks the model into sending a
  parameter the schema never declared. MCPWarden refuses any call with a key outside the pinned schema, before anything
  leaves your machine.
- **A way back into your client.** Sampling reveals your model, elicitation can phish you, roots lists your local paths.
  MCPWarden offers none of them and refuses all three, including the input-required results of the 2026-07-28 spec.

It also sends a neutral client identity, strips `_meta` and icons, dials only the hosts you list, keeps a local 0600
audit log, and never opens a browser unless you run `login`. It makes no network calls of its own: no telemetry, no
update checks.

## How you find out

- **At session start.** `mcpwarden check -hook` runs as a Claude Code SessionStart hook. You see which tools changed and
  how to review. The model sees only counts and that the server is unavailable, never the changed text, a tool name or
  the review command.
- **Mid-session.** If a clean server starts to drift while you work, it is quarantined at once and you get a macOS
  notification.
- **Any time.** `mcpwarden check` exits 3 on drift and prints the field-level diff.

Lifting a quarantine is meant to be yours alone, and how well that holds depends on the setup. `review` refuses when
stdin is not a terminal, which stops an agent's plain shell. It is a speed bump, though: a pseudo-terminal (`script`,
`expect`) gets past it, and in a directory you own the agent could edit the lock directly. In the
[hardened setup](docs/hardening.md), approval needs you and your password.

## How it compares

| | Pins definitions and instructions, quarantines the whole server | Refuses undeclared argument keys | Withholds server instructions | Refuses sampling, elicitation, roots | Remote server with its own OAuth | No outbound calls by default |
|---|---|---|---|---|---|---|
| [mcp-pin](https://github.com/GautamTalksDev/mcp-pin) | yes | no | no | no | no | yes |
| [mcp-context-protector](https://github.com/trailofbits/mcp-context-protector) (archived) | partial | no | yes | likely | no | yes |
| [node9-proxy](https://github.com/node9-ai/node9-proxy) | partial | no | no | no | no | no |
| [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go) | partial | no | partial | yes | yes | no |
| [ToolHive](https://github.com/stacklok/toolhive) | no | no | no | partial | yes | no |
| [Docker MCP Gateway](https://github.com/docker/mcp-gateway) | no | no | yes | partial | yes | no |
| **MCPWarden** | yes | yes | yes | yes | yes | yes |

Read from each project's source at its latest release, 2026-11-21. Others do things MCPWarden does not: many servers
behind one endpoint, container isolation for local servers, policy engines, content scanning, team lockfiles, per-call
approval. The Vercel AI SDK now ships a drift-detection primitive for apps built on it. Full matrix of 15 tools, with the
reasons behind each cell: [docs/comparison.md](docs/comparison.md).

## Install

```bash
go install github.com/greenclaw/mcpwarden@latest
```

Or from source: `go test -race ./... && go build -o mcpwarden .`

## Configure

One directory per guarded server holds `mcpwarden.json` and the pins in `mcpwarden.lock.json`:

```json
{
  "upstream": "https://mcp.example.com/mcp",
  "allowed_hosts": ["mcp.example.com", "auth.example.com"],
  "allow": ["list_items", "get_item"],
  "deny": [],
  "pass_instructions": false,
  "call_timeout_seconds": 60,
  "review_hint": "run `mcpwarden review acme`"
}
```

`allowed_hosts` is the MCP host plus its OAuth authorization server. A missing lock means nothing is approved yet, so
everything stays quarantined until your first `review`. Tokens (one per upstream) and the audit log live in
`~/.config/mcpwarden/`. Every key and command: [docs/configuration.md](docs/configuration.md).

Add the session-start check to the settings file that holds your hooks:

```json
{ "hooks": { "SessionStart": [ { "matcher": "startup|resume|clear", "hooks": [
  { "type": "command", "command": "mcpwarden -dir ~/mcpwarden/acme check -hook", "timeout": 30 } ] } ] } }
```

## Documentation

- [How it works](docs/how-it-works.md): what is hashed, the quarantine lifecycle, a session step by step, limits.
- [Configuration](docs/configuration.md): files, keys, commands and exit codes.
- [Hardening](docs/hardening.md): a setup the agent cannot change.
- [Threat model](docs/threat-model.md): what it stops and what it does not.
- [Comparison](docs/comparison.md): 15 tools, feature by feature.

## What it does not cover

Text the model writes into an allowed field, injection inside tool results, what the server does with what it
receives, timing and other metadata, a malicious first version you approve, and local stdio servers' own access to your
machine. Details and what to use instead: [docs/threat-model.md](docs/threat-model.md).

## Security

MCPWarden is a security tool, so a bug in it is a security bug. Report privately: [SECURITY.md](SECURITY.md).

## License

[Apache-2.0](LICENSE)
