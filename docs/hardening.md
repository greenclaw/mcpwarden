# Hardening

mcpwarden protects you from the server. Something has to protect mcpwarden from the agent: an agent that can edit
`mcpwarden.lock.json`, swap the binary or register the server directly can undo every guarantee. The setup below moves
all of that out of the agent's reach. The cost is that changing it needs your password.

```mermaid
flowchart TB
  subgraph root["root-owned, read-only for you and the agent"]
    B["/usr/local/bin/mcpwarden"]
    D["/etc/mcpwarden/acme/<br/>mcpwarden.json, mcpwarden.lock.json"]
    M["Claude Code managed settings<br/>allow only this command, deny the direct URL"]
  end
  subgraph user["yours (and the agent's)"]
    T["~/.config/mcpwarden<br/>tokens, audit log"]
    R["review copy of the lock"]
  end
  CC["Claude Code"] --> B
  B --> D
  B --> T
  R -. "you: approve, then sudo install" .-> D
```

## Steps (macOS paths; adapt for Linux)

1. **Install the binary root-owned**: `sudo install -o root -m 755 mcpwarden /usr/local/bin/mcpwarden`.
2. **Keep the server directory root-owned**: `sudo install -d -o root -m 755 /etc/mcpwarden/acme` and install
   `mcpwarden.json` and the reviewed `mcpwarden.lock.json` into it with mode 644. mcpwarden only reads there.
3. **Review in a copy, install with sudo.** Run `mcpwarden -dir ~/mcpwarden-review/acme review` as yourself (it uses
   your token), read the diff, then `sudo install` the new lock into `/etc/mcpwarden/acme`. Put `~/mcpwarden-review` under
   git to keep a history of what you approved.
4. **Allow only this command** in Claude Code managed settings (`/Library/Application Support/ClaudeCode/managed-settings.json`
   on macOS, root-owned):

   ```json
   {
     "allowManagedMcpServersOnly": true,
     "allowedMcpServers": [
       { "serverCommand": ["/usr/local/bin/mcpwarden", "-dir", "/etc/mcpwarden/acme"] }
     ],
     "deniedMcpServers": [ { "serverUrl": "https://mcp.example.com/*" } ],
     "permissions": { "deny": ["Bash(script:*)", "Bash(expect:*)", "Bash(unbuffer:*)"] }
   }
   ```

   Add an entry for every other MCP server you trust directly (`serverUrl` for remote ones). A server registered with a
   different command or URL is then refused.
5. **Run the check from managed hooks too**, so a project cannot drop it: add the SessionStart hook from
   [configuration.md](configuration.md) to the managed settings, with `allowManagedHooksOnly` if you control all hooks
   there.

## Verify

- `ls -l /usr/local/bin/mcpwarden /etc/mcpwarden/acme` shows root as owner.
- A fresh `claude -p "list your tools"` shows only the allowlisted tools of the server.
- `echo y | mcpwarden -dir /etc/mcpwarden/acme review` fails (no terminal), and running it at a terminal with changes to
  review refuses before asking, because the lock is root-owned.
- Corrupting a hash in your review copy and running `mcpwarden -dir ~/mcpwarden-review/acme check` exits 3.
