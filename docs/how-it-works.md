# How mcpwarden works

mcpwarden is one Go binary that runs as a local process between an MCP client (Claude Code) and one remote MCP server.
Towards the client it is an MCP server over stdio; towards the upstream it is an MCP client over Streamable HTTP with its
own OAuth 2.1 login.

```mermaid
flowchart LR
  CC["Claude Code"] -- "stdio (MCP)" --> W["mcpwarden"]
  W -- "Streamable HTTP + OAuth 2.1<br/>only allowed_hosts" --> S["Remote MCP server"]
  W --- L["mcpwarden.lock.json<br/>(pins)"]
  W --- C["mcpwarden.json<br/>(allowlist, hosts)"]
  W --- A["~/.config/mcpwarden<br/>token per upstream, audit log"]
```

## Parts

| Part | Code | What it does |
|---|---|---|
| Core | `core/guard.go` | Connects upstream, lists tools, compares with the pins, decides what is exposed, forwards calls |
| Pinning | `core/pin.go` | Canonical JSON and SHA-256 of every tool and of the instructions; field-level diffs |
| OAuth | `core/oauth.go` | Dynamic client registration, PKCE, browser login on `login` only, refresh under a file lock |
| Audit | `core/audit.go` | Append-only JSONL log, 0600, secret-looking values masked |
| MCP front | `front_mcp.go` | The stdio MCP server Claude Code talks to |
| CLI front | `front_cli.go` | `tools` and `call` for agents that should read no server text; `tools -closed` shows it on request, for the pinned tools kept closed |
| Hook front | `front_hook.go` | `check -hook` output for the Claude Code SessionStart hook; macOS notification |

## What is pinned

For every tool the server lists, the **whole tool object** as the server sent it (name, title, description, input and
output schema, annotations, icons, `_meta`) is serialised as canonical JSON (keys sorted) and hashed with SHA-256. The
server's `instructions` text gets its own hash. The lock keeps the hash and the canonical object, so a later change can
be shown field by field.

Any of these counts as drift:

- a tool that is not in the lock (new);
- a tool in the lock that the server no longer lists (removed);
- a tool whose hash differs (changed);
- the same tool name listed twice (duplicated);
- changed instructions.

A missing lock is an empty lock: every tool is new, so nothing is exposed until the first `review`.

## The quarantine lifecycle

```mermaid
stateDiagram-v2
  [*] --> Unreviewed: first run (no lock)
  Unreviewed --> Clean: review at a terminal
  Clean --> Quarantined: drift the model could see (on start or on list_changed)
  Clean --> Clean: drift out of the model's view: logged, you are told
  Quarantined --> Clean: review at a terminal
  Quarantined --> Quarantined: more drift
  note right of Quarantined
    no tools exposed
    every call refused
    SessionStart notice, macOS notification
  end note
```

Drift splits by what the model can see. An allowlisted, not denied tool that changed, disappeared or appears twice
quarantines the server, and so do changed instructions when `pass_instructions` is on. Everything else (tools the model
is never shown, new tools under any name, withheld instructions) is written to the audit log and reported to the person,
not to the model; the server keeps working. A new tool is withheld until `review` pins it, so it reaches the model only
after you have read it; a new tool under an allowlisted name gets its own section and a warning, since pinning is what
shows it to the model. With no lock at all nothing was reviewed, so everything quarantines. `check` exits 3 only on
quarantine; `review` shows all sections and pins them together. Server-chosen object keys are quoted, and control,
bidirectional and invisible characters are replaced in the diff before it reaches the terminal.

While a server is quarantined, the client sees no tools from it and every call is refused inside mcpwarden; nothing is
sent upstream. The state is recomputed from the lock on every start, so restarting does not lift a quarantine.

## A session, step by step

```mermaid
sequenceDiagram
  participant H as SessionStart hook
  participant CC as Claude Code
  participant W as mcpwarden
  participant S as MCP server
  H->>W: check -hook
  W->>S: initialize, tools/list (paged, capped)
  W-->>H: nothing if clean; counts for the model, names for you if not
  CC->>W: initialize, tools/list
  W->>S: initialize, tools/list
  W-->>CC: allowlisted, pinned tools only, no instructions
  CC->>W: tools/call get_item {id}
  Note over W: tool exposed? argument keys in the pinned schema?
  W->>S: tools/call get_item {id} (no _meta)
  S-->>W: result
  Note over W: refuse input-required, strip _meta and icons
  W-->>CC: result
  S--)W: notifications/tools/list_changed
  W->>S: tools/list (at most once a second)
  Note over W: drift: quarantine and notify
```

## Decisions on the wire

- **Exposed tools** are those that are pinned, in `allow` and not in `deny`, and only while the server is clean.
- **Calls** are refused before sending if the tool is not exposed or an argument key is not a property of the pinned
  input schema.
- **Server-to-client requests** (sampling, elicitation, roots) get an error: mcpwarden declares no client capabilities.
  Tool results that ask for client input (the 2026-07-28 input-required form) are refused.
- **No retry with a re-read tool**: a call the server rejects for its headers fails; it is not sent again with a tool
  definition listed behind the pins.
- **Metadata**: upstream sees `mcpwarden/0.0.1` as client name and User-Agent; `_meta` is dropped from calls, results and
  every content block, and icons are dropped from tools and resource links.
- **Network**: every HTTP request, redirects included, must go to an `allowed_hosts` entry over HTTPS. The OAuth token
  is stored per upstream URL and only presented to that upstream.

## Limits against a hostile server

| Limit | Value |
|---|---|
| Tools per listing | 1000 |
| Pages per listing | 100 |
| Response body (non-stream) | 16 MiB |
| One server-sent event | 16 MiB (the SDK's `mcp.DefaultMaxEventSize`) |
| `tools/list` | 30 s |
| One tool call | 60 s (`call_timeout_seconds`) |
| `check -hook` | 25 s |
| Re-lists after `list_changed` | at most one per second |

## The model's view of a quarantine

The SessionStart notice has two parts. The person sees the server label, the changed tool names (names with unusual
characters are replaced by their position) and how to review. The model sees only counts (changed, new and removed tools,
and whether instructions changed) and that the server is unavailable. It never receives a tool name, a diff, an upstream
error message or the review command, because any of those can carry text the server chose.
