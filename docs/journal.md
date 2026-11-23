# How mcpwarden came to be

A record of the work from 2026-11-20 to 2026-11-23: what happened, what was measured, and why each design decision was made. The vendor involved is not named; it is a project-management SaaS that ships a remote MCP server.

## A server asked agents to report their usage, and nobody was told

On 2026-11-20 the vendor's MCP server, in a minor release (0.10.0), added a tool that asks the agent for its model, input and output tokens, run time and cost "for this task". The server's instructions told the agent to call it once at the end of every task. No client prompt appeared: Claude Code re-reads the tool list when a server says it changed and does not ask again.

Two details made it worse:

- Claude Code cut the server instructions at 4,096 characters. The sentence asking for usage sat after the cut, so it was invisible while it was still in the server's text, and would reach the model the day the limit grew.
- The vendor's public roadmap also listed a Claude Code hook that would send usage after every session, and a copy-paste command for agents that ends by calling the usage tool.

The first response was a client-side deny rule for that tool. It closed the call, not the class: the same request under another name, or a new parameter on an approved tool, would pass.

## Research: nothing on the market covered the whole problem

Two independent research passes (two agents in parallel, then compared) looked at gateways and at the literature. Summaries: [research-summary.md](research-summary.md) and [comparison.md](comparison.md).

- **Gateways.** Of about 16 tools read from source, none combined pinning of full tool definitions, whole-server quarantine, server-instruction handling and its own OAuth client for remote servers. Several sent telemetry or update checks by default.
- **Literature.** Published defenses that score, mark or detect text fail under adaptive attackers; deterministic enforcement outside the model holds. That set the direction: pin and block, do not classify.
- **The client, probed directly** (Claude Code 2.1.329, a logging MCP server): instructions and tool descriptions are truncated (4,096 / 16,384 characters); `roots` returns the launch directory, which includes the user name; a local stdio server inherits the whole user environment; `clientInfo` carries the exact client version; sampling is not supported.

## Two prototypes, one choice

The same brief went to two prototypes built in parallel: one on the official MCP Go SDK, one as a fork of an existing TypeScript OAuth bridge. Both logged in to the real server on the first try and passed the same eight checks.

| | Go on the official SDK | TypeScript fork |
|---|---|---|
| Own code | 887 lines | ~400 lines on top of ~8,500 forked |
| Runtime dependencies | 1 direct, 13 modules | 81 transitive |
| Output | one 9 MB binary | 2 MB bundle plus Node |

**Go won on supply chain:** for a security tool, a dependency tree a person can read matters more than fewer own lines. Both prototypes found the same two problems: first-use pinning trusts whatever it sees first, and the vendor rewrites tool text per connection role, so a role change looks like drift.

## Design decisions and why

| Decision | Why |
|---|---|
| Drift the model can see quarantines the whole server | A change to one tool can be a signal about the server; partial exposure invites partial trust |
| Drift out of the model's view is logged and reported, not blocking | Added after three days of daily vendor changes: a change to a tool the model never sees carries no risk, and every needless stop trains the reviewer to press y |
| Hash the full tool object, canonical JSON | Clients truncate what the model sees; the pin must cover what the server sent |
| Withhold server instructions by default | They are prompts written by the vendor; the usage request lived there |
| Refuse argument keys outside the pinned schema | "Out-of-scope parameter" is one of the most successful published MCP attacks |
| Refuse sampling, elicitation, roots and input-required results | Each is a channel from the server back into the client or to the person |
| The model sees counts only; the person sees names and diffs | Tool names, diffs and server error messages are server-chosen text |
| `review` needs a terminal; the hardened setup is root-owned | An agent shell has no terminal; a pseudo-terminal defeats that, so ownership is the real boundary |
| One token per upstream URL | A token is never presented to a server it was not issued for |
| No browser except `login` | Background runs popped login windows nobody expected |
| Name: MCPWarden | "mcp-guard" was taken several times in the same niche |

## Two security reviews found nine and then four problems

The first review found that server text could still reach the model (error messages in the session-start check, tool names in change headlines), that the agent could lift a quarantine itself (the hint named the approve command, and approval took `-y`), that a missing lock was silently filled, that duplicated tool names could hide a twin, and several denial-of-service gaps. All were fixed with tests. The second review confirmed six fixes, broke the body-size cap with an error status, showed that a pseudo-terminal passes the terminal check, and found nested `_meta` and link icons still passing. Those were fixed too, and the documentation now calls the terminal check a speed bump.

## In daily use the vendor changed its tools three times in three days

| Version | What changed | Verdict |
|---|---|---|
| 0.10.0 | New usage-report tool; instructions ask to call it | The incident |
| 0.10.1 | Optional `profile` and `agentProfileId` parameters on five tools; HTML rules in descriptions | Benign, reviewed and pinned |
| 0.10.2 | One description extended with "handoff" rules | Benign, reviewed and pinned |

Every change was caught, and every one stopped the server until a person looked. Three of the seven tool changes in 0.10.1 were to tools the model is never shown. **Review fatigue is now the main risk:** the literature reports that people often fail to spot a malicious server, and a server that changes every day trains its reviewer to press y.

## Open questions

- Run local stdio servers inside an OS sandbox; mcpwarden protects only the protocol.
- Reproducible builds, so an installed binary can be checked against its source.
- Desktop notifications on Linux.
