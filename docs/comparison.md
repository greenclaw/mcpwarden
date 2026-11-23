# How mcpwarden compares

Client-side protection against untrusted MCP servers, compared feature by feature.

As of 2026-11-21. Each tool was read at the source of its latest release tag (or latest commit
when there is no release). Verdicts come from code, not READMEs. Star counts were fetched from the GitHub API on 2026-11-21.

Legend: **Y** yes, **P** partial (see notes), **N** no, **U** unverified, **Y\*** likely yes, but it relies on an
upstream SDK default that was not checked, **n/a** not applicable (scanner, not a proxy).

## Features compared

| # | Feature (as mcpwarden implements it) |
|---|---|
| F1 | SHA-256 pin of every full tool definition **and** of server instructions; a changed, removed or duplicated tool the model can see, or changed instructions it is given, quarantines the **whole server** until a person approves the diff at a terminal; other drift is logged and reported |
| F2 | Tool allowlist, and refusal of calls whose argument keys are outside the pinned schema |
| F3 | Server `instructions` withheld from the model by default (optional human-written summaries) |
| F4 | sampling / elicitation / roots not advertised and refused, including 2026-07-28 input-required results |
| F5 | Neutral clientInfo / User-Agent; `_meta` stripped both ways |
| F6 | Network allowlist of hosts |
| F7 | Local audit log with 0600 permissions |
| F8 | Session-start check reports quarantine to the person (names) and the model (counts only); desktop notification on mid-session drift |
| F9 | No telemetry and no update checks by default; single binary; minimal dependencies |

Extra column **Remote**: can it front a remote Streamable-HTTP server and do the OAuth 2.1 client flow itself
(DCR, PKCE, refresh)?

## Feature matrix

| Tool | License | Lang | Latest release | Stars | F1 | F2 | F3 | F4 | F5 | F6 | F7 | F8 | F9: outbound by default | Direct deps | Remote |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| [mcp-pin](https://github.com/GautamTalksDev/mcp-pin) | MIT | JS | v0.2.4, 2026-10-31 | 4 | **Y** | N | N | N | N | N | N | P | none in the proxy; `lookup` and `lock` commands call out | 0 | N (stdio) |
| [mcp-context-protector](https://github.com/trailofbits/mcp-context-protector) (archived) | Apache-2.0 | Python | no release; last commit 2026-02-13 | 228 | P | P | **Y** | Y\* | Y\* | N | N | P | none | 3 | N |
| [node9-proxy](https://github.com/node9-ai/node9-proxy) | Apache-2.0 | TS | v2.65.8, 2026-11-20 | 225 | P | P | N | N | N | P | Y (umask) | P | **yes**: malicious-package index and registry lookups | 14 | N (stdio) |
| [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go) | MIT | Go | v0.74.0, 2026-11-19 | 427 | P | P | P | Y | P | N | Y | P | **yes**: telemetry heartbeat and update check | 44 | Y |
| [mcpgate](https://github.com/SlateGitOrg/mcpgate) | MIT | Python | no release; last commit 2026-10-26 | 0 | P | P | Y | Y\* | P | N | Y | P | none | 10 | P (no OAuth client) |
| [RugSnare](https://github.com/Paraphern/rugsnare) | Apache-2.0 | JS (+Go) | v1.6.0, 2026-11-07 | 6 | P | P | N | N | N | N | P | P | update check in the native binary only | 0 | P (static bearer) |
| [mcp-guardian](https://github.com/eqtylab/mcp-guardian) | Apache-2.0 | Rust | v0.6.0, 2025-04-08 | 205 | N | N | N | N | N | N | P | P | none | 16 (core) | N (stdio) |
| [mcp-guard (General-Analysis)](https://github.com/General-Analysis/mcp-guard) | MIT | TS | tag v1.0.3 (2025-07-09), no GH release | 57 | N | P | Y | Y\* | P | N | N | N | none (cloud guard is opt-in) | 3 | N (stdio) |
| [mcp-guard (flickzoz)](https://github.com/flickzoz/mcp-guard) | MIT | Python | no release; last commit 2026-08-14 | 91 | n/a | n/a | n/a | n/a | n/a | n/a | n/a | N | none | 0 | n/a (static config scanner) |
| [mcp-guard (permission-protocol)](https://github.com/permission-protocol/mcp-guard) | MIT | TS | v0.3.1, 2026-10-30 | 13 | N | P | N | N | N | N | Y (umask) | P | none (receipt endpoint is opt-in) | 2 | N (stdio) |
| [ToolHive](https://github.com/stacklok/toolhive) | Apache-2.0 | Go | v0.67.0, 2026-11-20 | 2346 | N | P | N | P | P | **Y** (containers) | P (opt-in, 0600) | N | **yes**: update check and usage metrics | 108 | Y |
| [Docker MCP Gateway](https://github.com/docker/mcp-gateway) | MIT | Go | v0.44.3, 2026-10-26 (pre-release) | 1642 | N | P | Y | P | P | P | P | N | **yes**: OTel metrics via Docker Desktop | 47 | Y |
| [agentgateway](https://github.com/agentgateway/agentgateway) | Apache-2.0 | Rust | v1.7.0, 2026-10-27 | 6333 | N | P | N | P | N | P | Y (stdout) | N | none | ~139 | P (inbound OAuth only) |
| [ContextForge](https://github.com/IBM/mcp-context-forge) | Apache-2.0 | Python | v1.1.1, 2026-11-10 | 4868 | P (scan) | P | P | P | N | P | P (off) | N | none found | 49 | Y |
| [Lasso MCP Gateway](https://github.com/lasso-security/mcp-gateway) | MIT | Python | v1.2.0, 2026-01-21 | 403 | P (scan) | P | Y | Y\* | P | N | P | N | none (scan and cloud plugin opt-in) | 3 | N (stdio) |
| [agent-scan](https://github.com/snyk/agent-scan) (formerly mcp-scan) | Apache-2.0 | Python | v0.7.0, 2026-11-18 | 3266 | N | n/a | n/a | n/a | n/a | N | N | P (remote) | **yes**: the scan is a remote API call | 13 | n/a (scanner) |
| **mcpwarden** | Apache-2.0 | Go | unreleased | — | Y | Y | Y | Y | Y | Y | Y | Y | none | 1 (MCP Go SDK) | Y |

mcpwarden's row is checked against its own code and tests. F4 is enforced in code (no client capabilities declared, server requests and input-required results refused); a live server has not yet sent such a request.

## Also relevant: drift detection inside an SDK

Since 2026-07-08 the Vercel AI SDK ships [`fingerprintTools` and `detectToolDrift`](https://github.com/vercel/ai/blob/main/packages/ai/src/generate-text/tool-fingerprint.ts)
([#16902](https://github.com/vercel/ai/pull/16902)): a canonical hash of each tool's description, resolved input schema
and title, and a diff into added, removed and changed tools. It is a library primitive for applications built on that
SDK, not a guard for an existing client such as Claude Code: storing the baseline and deciding what to do on drift are
left to the application, and server instructions, annotations and output schemas are not part of the hash. It is good
evidence that pinning tool definitions is becoming the expected baseline.

## Where others are stronger

- **Multi-server aggregation**: mcpproxy-go, ToolHive (vMCP), Docker MCP Gateway, agentgateway, ContextForge, mcpgate,
  Lasso and General-Analysis mcp-guard all put many servers behind one endpoint. mcpwarden fronts one server per process.
- **Container isolation and egress control for local servers**: ToolHive runs stdio servers in containers, with a Squid
  egress allowlist that is on by default. Docker MCP Gateway gives one container per server, per-server egress proxies
  (off by default) and image signature checks. mcpproxy-go has optional Docker isolation, and node9 has an optional
  sandbox. mcpwarden targets remote servers, so it isolates no local process.
- **Policy engines and identity**: Cedar in ToolHive, CEL and external policy hooks in agentgateway, per-client RBAC and
  rate limits in mcpgate, and teams/SSO/RBAC in ContextForge.
- **Content scanning**: mcpproxy-go scans tool descriptions and instructions for poisoning. Docker scans traffic for
  secrets. Lasso, ContextForge and General-Analysis offer PII and injection guardrails. RugSnare and node9 scan results
  heuristically. mcp-context-protector quarantines suspicious responses.
- **Wider agent coverage**: node9 gates all Claude Code tools (Bash and file tools too, not just MCP) through hooks.
  agent-scan and mcp-pin discover the configs of about 9 clients each.
- **UI and maturity**: ToolHive, Docker, agentgateway and ContextForge have far more stars, contributors and operational
  features (Kubernetes operator, xDS, OTel, admin UI). mcpproxy-go has a web UI and a tray app, and mcp-guardian has a
  desktop app.
- **Team and CI workflows**: mcp-pin has a team lockfile, package version pinning and a managed-policy generator.
  RugSnare has signed pins, CI/SARIF output and pre-commit checks. permission-protocol has signed receipts that can be
  verified offline. Each of them pins things mcpwarden does not, such as package versions, prompts (mcp-pin) and output
  schemas (mcpproxy-go, RugSnare).
- **Human approval of single calls**: mcp-guardian and permission-protocol mcp-guard can hold individual messages or
  calls for a person to approve.

## Notes per tool

Evidence paths are relative to each repo at the release audited. Link base: `https://github.com/<repo>/blob/<tag>/`.

### mcp-pin ("heldfast"), v0.2.4
- F1 **Y**: `bin/attest.js` `check()` / `checkListing`. On first use it pins a hash of each whole tool object, of the
  prompts and of the instructions (from initialize or `server/discover`). Any addition, change or removal blocks the
  whole session until `mcp-pin approve`. This is the closest match to our F1.
- F2 N (tools/call is not gated). F3 N: instructions are forwarded once they verify (`release()`). F4 N: passthrough.
  It understands the 2026-07-28 `server/discover` and per-request `_meta`, but has no input-required handling.
  F5 N (`modernMeta` forwards the client's clientInfo and `_meta`).
- F7: no call log. The hash-chained pin/drift log in `~/.mcp-pin` is 0600 (`src/store.js`). F8 P: a JSON-RPC error
  names the review command, plus a stderr banner and a `lookup` MCP server. No hook, no desktop notification.
- F9: the proxy itself makes no calls. `lookup` fetches a project-run server list (override with `MCP_PIN_API`). `lock`
  queries npm and PyPI. `wrap` writes `npx -y mcp-pin@<ver>` into client configs, so npm is fetched on first start.
- stdio only; remote servers are skipped.

### mcp-context-protector, archived
- F1 P: `src/contextprotector/mcp_config.py` `_hash_tool_definition` / `_hash_instructions`. A new server or changed
  instructions block the whole server until CLI review. A changed tool is blocked on its own. The schema hash is lossy
  (nested schema is dropped).
- F2 P: `mcp_wrapper.py` `call_tool` lists approved tools only, but forwards unknown names downstream. F3 **Y**:
  instructions are not passed to the model, and a human sees them in `approval_cli`. F4 Y\*: the SDK `ClientSession` gets
  no callbacks (mcp 1.9.4). F5 Y\*: tools are rebuilt from the spec and results re-wrapped.
- Also: ANSI escape exposure and response quarantine (`quarantine.json`). Optional LlamaFirewall guardrail.
  Archived, so no further fixes.

### node9-proxy, v2.65.8
- F1 P: `src/mcp-pin.ts` `hashToolDefinitions` (SHA-256 of full tool objects) and `src/mcp-gateway/index.ts`. On drift
  the whole session is quarantined until `node9 mcp pin update`. Gaps: the first pin happens silently, instructions,
  prompts and resources are not covered, and pins unseen for 7 days are removed and later re-pinned silently
  (`daemon/mcp-reconciler.ts`). A repo-local `.node9/mcp-pins.json` takes precedence over the home pins file.
- F2 P: per-server `disabled` list plus policy rules; no argument-key check. F3, F4 and F5 N (passthrough).
- F6 P: kernel egress allowlist in sandbox mode only (`src/sandbox/firewall.ts`). F7: `~/.node9/audit.log` JSONL, mode
  left to umask (`src/audit/index.ts`).
- F8 P: Claude Code hooks are PreToolUse/PostToolUse/UserPromptSubmit. There is no session-start drift report and no
  desktop notification for pin drift.
- F9: on by default without login, it downloads a malicious-package index from OSV storage and looks up package names
  at npm, PyPI and OSV (turn off with `policy.packageCheck.enabled=false`). `scan-repo` sends a usage ping (turn off with
  `NODE9_NO_TELEMETRY=1` or `DO_NOT_TRACK=1`). After login it also syncs audit batches, the tool inventory and cost data
  to the vendor, and the cost sync runs even with `--local` (`cli.ts`).
- stdio only (`mcp-wrap.ts` skips URL servers).

### mcpproxy-go, v0.74.0
- F1 P: `internal/runtime/tool_quarantine.go` takes SHA-256 over name, description, input and output schema and the
  annotation hints, and holds each new or changed tool. The default `trust_mode=scan` auto-approves a change whose scan
  comes back clean (`internal/config/config.go`), so a human hold needs `trust_mode=manual`. Only newly added servers are
  quarantined as a whole. Instructions are re-scanned, not hashed.
- F2 P: `internal/server/mcp_input_validation.go` validates against the schema, so unknown keys are refused only when the
  schema sets `additionalProperties:false`. It fails open when the schema does not compile.
- F3 P: the aggregated endpoint replaces upstream instructions with its own. The single-server endpoint forwards them
  after a scan (`mcp_single_server.go`).
- F4 Y: empty ClientCapabilities, and input-required fields are dropped, not relayed
  (`internal/upstream/core/connection_lifecycle.go`, `internal/server/content_forward.go`).
- F5 P: clientInfo is always `mcpproxy-go`, which hides the agent but names the proxy. Agent-token mode adds
  `_auth_*` keys to the upstream arguments.
- F7: activity records in bbolt, 0600 (`internal/storage/bbolt.go`). F8 P: quarantine shows in the web UI, tray and CLI.
  Desktop notifications cover only connect, error and OAuth events.
- F9: telemetry is **on** by default. A heartbeat goes to `telemetry.mcpproxy.app` 5 minutes after start and then daily,
  with an anonymous id, a hashed machine id, counts and feature flags (turn off with `MCPPROXY_TELEMETRY=false`,
  `DO_NOT_TRACK` or `telemetry.enabled=false`). The daily GitHub update check is also on (turn off with
  `MCPPROXY_DISABLE_AUTO_UPDATE=true`).
- Stronger: aggregation, a poisoning scanner, a web UI and tray app, Docker isolation (opt-in), and OAuth with DCR, PKCE
  and refresh.

### mcpgate (no release)
- F1 P: `src/mcpgate/pinning.py` `reconcile` pins each tool on first use (name, title, description, schemas,
  annotations). Enforce mode hides and refuses only the changed tool. A removed tool only raises an alert. Instructions
  are not pinned.
- F2 P: per-client allow/deny globs plus a jsonschema check against the pinned schema (`gateway.py`
  `handle_call_tool`); extra keys are refused only with `additionalProperties:false`. F3 Y: it sends its own fixed
  instructions. F7 Y: hash-chained JSONL with 0600 (`audit.py`).
- Inbound OAuth bearer validation only. Upstream auth is static headers; there is no DCR/PKCE client. Zero stars, early
  stage.

### RugSnare, v1.6.0
- Both a runtime proxy (`run`, stdio or HTTP) and a CI/lockfile tool (scan, diff, pre-commit, SARIF).
- F1 P: `product/src/proxy.js` hashes name, description, schema and icons, and checks output schema and annotations
  too. Blocking happens per tool and only in `enforce`. The default mode is `observe`, which alerts only
  (`product/src/alerts.js` `DEFAULT_CONFIG`). Instructions are not pinned.
- F8 P: in enforce mode a `rugsnare_alert` tool is visible to the model; there is also an opt-in webhook.
- F9: the npm package has no telemetry. The native Go binary checks the vendor site for updates by default
  (`native/updatecheck.go`; turn off with `-no-update-check` or `RUGSNARE_NO_UPDATE_CHECK`). `wrap.js` writes an
  unpinned `npx -y rugsnare`.

### mcp-guardian, v0.6.0 (no release since 2025-04)
- A raw JSON-RPC passthrough (`mcp-guardian-core/src/proxy.rs`) with programmable Python interceptors and a desktop app
  for approving individual messages (`message_interceptor/manual_approval.rs`). No pinning and no default filtering.
- F7 P: logs full messages to `~/.mcp-guardian/logs/<name>.log`. The file is truncated on each start and its mode is
  left to umask. The per-server env is not applied (a TODO in `main.rs`), so the child process gets the whole parent
  environment.

### mcp-guard (General-Analysis), tag v1.0.3
- An aggregator (`src/index.ts`) that lists tools once at start with no hash, and ignores `list_changed`. Unknown
  argument keys are dropped silently by zod, not refused. Upstream instructions are dropped as a side effect.
- F9: the cloud guard is off by default. With `ENABLE_GUARD_API=true` it sends tool output to the vendor's API. The
  whole `process.env`, API key included, is passed to every child server.

### mcp-guard (flickzoz)
- A one-shot static scanner of client configs (`mcp_guard/scanner.py`, rules MCP-001..005 for secrets, shell injection,
  fetch-and-exec, broad filesystem access and unpinned packages). It is not a proxy. No network calls and zero
  dependencies; it can run in CI.

### mcp-guard (permission-protocol), v0.3.1
- A YAML rule engine (`src/engine.ts`) with a tool-name allowlist and `default_action: block`, plus a localhost approval
  UI for held calls (`src/approval-server.ts`). Signed receipts are written to `pp-receipts.jsonl` in the cwd
  (`src/receipt-log.ts`).
- No pinning. `tools/list` and `initialize` pass through (`src/frame.ts`).

### ToolHive, v0.67.0
- F1 N: `pkg/mcp/tools_list_response.go` only filters or renames. F2 P: name allowlist in `pkg/mcp/tool_filter.go`;
  Cedar policies can inspect arguments. F3 N: initialize is cached and passed through
  (`pkg/transport/proxy/streamable/initialize_cache.go`).
- F4 P: the shared-backend proxy rejects server-to-client requests because it cannot route the replies, not as a
  policy. vMCP forwards sampling and elicitation and relays input-required results (`pkg/vmcp/mrtr.go`).
- F6 **Y** for containerised servers: a Squid egress allowlist from the permission profile, with `--isolate-network` on
  by default (`pkg/container/docker/squid.go`). It does not cover remote servers.
- F7 P: audit log is opt-in (`--enable-audit`), file mode 0600 (`pkg/audit/config.go`).
- F9: on by default.
  - Update check: `pkg/updates/client.go` calls `updates.stacklok.com` with an anonymous instance id (turn off with
    `TOOLHIVE_SKIP_UPDATE_CHECK=true`).
  - Usage metrics: `pkg/usagemetrics/` reports tool-call counts, client types and feature flags (turn off with
    `TOOLHIVE_USAGE_METRICS_ENABLED=false` or `disable_usage_metrics`).
  - Both are skipped in CI.
- Does OAuth to remote servers with DCR, PKCE and refresh (`pkg/auth/oauth`, `pkg/auth/dcr`). Kubernetes operator,
  desktop UI.

### Docker MCP Gateway, v0.44.3
- F1 N: cosign image-signature verification (`pkg/gateway/pull.go`), but tool lists are reloaded silently when they
  change (`pkg/mcp/mcp_client.go`). F2 P: tool allowlist plus a fail-closed Desktop policy hook
  (`pkg/gateway/tool_policy.go`). F3 Y: its own server has no instructions (`pkg/gateway/run.go`).
- F4 P: for stdio upstreams, sampling is advertised but refused, elicitation is passed through, and roots are forwarded
  to every server. F5 P: clientInfo `docker`; `_meta` passes through.
- F6 P: per-server `allowHosts` egress proxies, only with `--block-network`, which is off by default.
- F7 P: `--log-calls` writes to stderr; the `--log` file is 0644.
- F9: under Docker Desktop it sends OTel metrics (tool calls with server, tool and client names) to the endpoint in the
  Docker context, which Desktop forwards (`pkg/telemetry/telemetry.go`). To stop it, turn off the usage-statistics
  setting in Docker Desktop or remove the context's otel endpoint. The catalog is fetched from Docker's site. Needs a
  Docker engine.
- Strong on container isolation, secret blocking (`--block-secrets`, on by default) and OAuth with DCR, PKCE and
  refresh.

### agentgateway, v1.7.0
- A gateway for many servers, users and tenants (`crates/agentgateway/src/mcp/`). It has no pinning.
- F2 P: CEL tool authorization per identity (`mcp/rbac.rs`). F3 N: instructions are merged and passed through
  (`mcp/handler.rs` `get_info`).
- F4 P: capabilities are stripped only for legacy clients, and direct server requests on modern streams are refused
  (`reject_direct_request`). F5 N: clientInfo `agentgateway`, and the client's `_meta` is copied upstream.
- F9: no telemetry found; OTLP is sent only when configured. OAuth is inbound only, and upstream auth is static,
  passthrough or cloud credentials.

### ContextForge, v1.1.1
- F1 P (scan): `mcpgateway/services/tool_validation_policy.py` applies CEL and pattern refusal to descriptions. There is
  no hash, and refresh silently overwrites descriptions and schemas (`gateway_service.py`).
- F2 P: virtual-server allowlist plus validation against the current, unpinned schema. F3 P: an operator can override or
  strip instructions (`server_service.py`).
- F4 P: sampling is answered with a mock, roots set by the admin are returned, and elicitation is forwarded by default
  (`MCPGATEWAY_ELICITATION_ENABLED=True`).
- F6 P: an SSRF blocklist is on by default; it is not a host allowlist. F7 P: the audit trail is off by default.
- Hosted multi-tenant gateway with an admin UI, RBAC/SSO, plugins and upstream OAuth (DCR, PKCE).

### Lasso MCP Gateway, v1.2.0
- F1 P (scan, opt-in `--scan`): regex reputation scan of descriptions; a flagged server is blocked as a whole. There is
  no hash, so a changed tool that passes the regex goes through.
- F3 Y: the upstream InitializeResult is never forwarded (`server.py`). F4 Y\*: SDK defaults, with the version unpinned.
- F9: off by default. `--scan` queries npm, GitHub and Smithery. The `-p lasso` plugin sends tool-call text to the
  vendor's classification API.

### agent-scan (formerly invariantlabs mcp-scan), v0.7.0
- A scanner only; this version has no proxy mode. `--storage-file` is accepted but unused (`cli.py`), so drift
  tracking, if any, happens server-side (unverified).
- F9: **on** by default, and required for a scan. `verify_api.py` sends hostname, username, machine id, the full tool
  signatures including instructions, and skills to `api.snyk.io`. Secrets are redacted first
  (`pipelines.py`). Without a token it exits. The `inspect` command is local-only, or `--analysis-url` points the scan at
  your own server.
- Opt-in hooks send SessionStart, PreToolUse and prompt events to the vendor's monitor (`guard.py`).

## Also seen, not audited

These turned up in generic searches but were too small or too new for a source audit: hyprmcp/mcp-gateway (OAuth proxy
with DCR, 92 stars), bountyyfi/mcp-watchdog, ressl/mcp-firewall, technosiveuk-ui/SentinelMCP, saurabh-yergattikar/ShieldMCP,
TsvetanG2/mcpward (contract testing), doxuta/mcpvet (CI lockfile).

## Could not verify (other tools)

- **Items marked Y\*.** These depend on upstream SDK defaults that were not read: the TS SDK for General-Analysis, and the
  Python `mcp` SDK for mcpgate, Lasso and context-protector, where the claim is that a `ClientSession` with no callbacks
  advertises nothing.
- **Docker telemetry.** Whether `DOCKER_CLI_OTEL_EXPORTER_OTLP_ENDPOINT` only redirects the export or can disable it.
- **agent-scan.** Whether drift between scans is tracked server-side.
- **Lasso.** Whether extra argument keys are dropped or refused.
- **mcp-context-protector.** Whether the optional LlamaFirewall downloads a model.
- **ContextForge.** The clientInfo and User-Agent sent upstream (SDK and httpx defaults).
- **Dependency counts.** Approximate direct runtime dependencies from the manifests (agentgateway is approximate; the
  RugSnare count covers npm only).
- **Release dates.** GitHub release dates. General-Analysis has only a tag, so its date is the tagged commit. mcpgate,
  flickzoz and mcp-context-protector have no releases and were read at their latest commit. The Docker v0.44.3 release
  is flagged as a pre-release.
