# Security policy

mcpwarden is a security tool, so a bug in it is a security bug by default.

## Reporting a vulnerability

Please report privately through GitHub: **Security → Report a vulnerability** on this repository. Do not open a public issue for anything that could let a server, a model or a local process bypass a guarantee listed below.

Include the version (commit), your OS, the config you used (redact tokens) and the smallest reproduction you have. Expect a first reply within a week.

## What mcpwarden guarantees

These are the properties a report can break:

1. A tool is exposed only if it is in the allowlist **and** its full definition matches the pinned hash.
2. Any drift of the upstream server (new, changed, removed or duplicated tool, changed instructions) exposes **no** tools until the lock is approved again. That approval is protected from the agent only in the [hardened setup](docs/hardening.md) (root-owned lock); the terminal check of `approve` alone is a speed bump.
3. A call whose argument keys are not in the pinned input schema is refused before anything is sent.
4. Server instructions never reach the client unless `pass_instructions` is set.
5. Sampling, elicitation and roots requests, and input-required results, are refused.
6. Only `allowed_hosts` are dialed; the OAuth token is never sent to any other host.
7. The model never receives server-authored text through `check -hook`: it sees counts of changed, new and removed tools, never names, diffs, error text or the review command.
8. mcpwarden itself makes no network calls except to the upstream MCP host and its authorization server: no telemetry, no update checks.

## Out of scope

See [docs/threat-model.md](docs/threat-model.md#what-mcpwarden-does-not-cover): text the model writes into an allowed field, injection inside tool results, what the server does with data it receives, timing and metadata, and a local server process's own access to your machine.
