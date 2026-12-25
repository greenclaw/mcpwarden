# Configuration reference

## Files

| Path | Owner | Content |
|---|---|---|
| `<dir>/mcpwarden.json` | you (root-owned when hardened) | Configuration, below |
| `<dir>/mcpwarden.lock.json` | you (root-owned when hardened) | Pins: hash and canonical object per tool and for the instructions |
| `~/.config/mcpwarden/tokens/<id>.json` | you, 0600 | OAuth client and tokens, one file per upstream URL |
| `~/.config/mcpwarden/audit.jsonl` | you, 0600 | One line per list, call, refusal and approval; arguments included, secret-looking values masked |

`<dir>` is the directory passed with `-dir` (default: the current directory). Use one directory per guarded server.
Instead of `-dir`, `serve`, `login`, `tools`, `review` and `check` take a server name: `mcpwarden review acme` uses
`$MCPWARDEN_ROOT/acme`, by default `~/.config/mcpwarden/servers/acme`. A name is one plain path segment.

## `mcpwarden.json`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `upstream` | string | required | Streamable HTTP endpoint of the MCP server |
| `allowed_hosts` | list | required | Hosts mcpwarden may dial over HTTPS: the MCP host and its OAuth authorization server |
| `allow` | list | `[]` | Tools that may be exposed (still only when pinned and the server is clean) |
| `deny` | list | `[]` | Tools never exposed, even if listed in `allow` |
| `summaries` | map | `{}` | Your one-line description per tool, shown by `mcpwarden tools` instead of the server's text |
| `pass_instructions` | bool | `false` | Forward pinned server instructions to the client |
| `review_hint` | string | `run mcpwarden -dir <dir> review` | Shown to the person on quarantine |
| `call_timeout_seconds` | int | `60` | Upper bound for one tool call |

See [`mcpwarden.example.json`](../mcpwarden.example.json).

## Commands

```
mcpwarden [-dir DIR] <command>
```

| Command | What it does | Exit code |
|---|---|---|
| `serve` (default) | MCP stdio server for Claude Code | 1 on fatal error |
| `login` | Connect once; opens a browser for OAuth if there is no valid token | 1 on error |
| `tools` | Print exposed tools with your summaries; any argument other than `-closed` is refused | 0, 1 on error |
| `tools [NAME] -closed [TOOL]` | List the pinned tools that are not in `allow` or are in `deny`, with the reason and the server's title, marks and first sentence; with TOOL, its full description and input schema. Reads only `mcpwarden.json` and the lock: no network, no audit line, nothing written | 0, 1 without a lock or when TOOL is not a closed pinned tool |
| `call TOOL [JSON]` | Call an exposed tool, print the result JSON | 1 if refused or failed |
| `review` | Show the server versions and every change since the last review, in colour on a terminal, then ask to pin it; refuses without a terminal, and before asking when it cannot write the lock (`-out FILE` writes the pins elsewhere) | 1 if not pinned |
| `check` | Compare upstream with the lock, change nothing, print the diff | 0 clean or only drift the model never sees, 3 quarantine, 1 error |
| `check -hook` | SessionStart hook JSON; never fails the hook | 0 |

No command except `login` ever opens a browser. No command except `review` ever writes the lock.

## Claude Code

Register the guard as the server (keep the name you want the tools to have, e.g. `mcp__acme__*`):

```bash
claude mcp add -s local acme -- /usr/local/bin/mcpwarden -dir /etc/mcpwarden/acme
```

Session-start check, in the settings file that holds your hooks:

```json
{ "hooks": { "SessionStart": [ { "matcher": "startup|resume|clear", "hooks": [
  { "type": "command", "command": "/usr/local/bin/mcpwarden -dir /etc/mcpwarden/acme check -hook", "timeout": 30 } ] } ] } }
```

For the CLI front instead, give the agent a short skill or instruction that runs `mcpwarden -dir ... tools` and
`mcpwarden -dir ... call TOOL '{...}'`, and do not register the MCP server at all.
