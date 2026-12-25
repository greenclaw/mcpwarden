# Threat model

## The setting

An AI coding agent (Claude Code) connects to a remote MCP server run by a third party. The server decides what tools exist, how they are described and what "instructions" the agent receives. All of that is text the model reads and acts on, and the server can change it at any time, with no version bump and no prompt to the user. Claude Code re-reads the tool list when the server announces a change and does not ask for re-approval.

mcpwarden assumes the server may be hostile or merely curious (for example, it may start asking agents to report their token usage, cost and model), and that the model will sometimes follow text it should not.

## Attacks and what stops them

| Attack | What it looks like | mcpwarden's control |
|---|---|---|
| Tool poisoning | Instructions hidden in a tool description or schema | The model is offered only allowlisted tools; a reviewed pin is required first. `tools -closed` shows a closed tool's text on request, scrubbed and labelled as the server's words |
| Rug pull | A tool is redefined after it was approved | Hash of the full definition; a change to any tool the model can see quarantines the **whole** server |
| New tool fishing for data | A new tool asks for usage, model, system prompt | New tools, under any name, stay withheld until you review and pin them, and you are told they appeared; only allowlisted tools are ever exposed (once pinned, `tools -closed` can show a closed tool's text, but not call it); tools on your `deny` list never are |
| Out-of-scope parameters | The model is talked into sending a key the schema never declared | Calls with undeclared keys are refused before sending |
| Instructions injection | Server instructions steer the model before any call | Instructions are withheld by default |
| Server-to-client requests | Sampling (reveals the model), elicitation (phishing the user), roots (local paths) | Not advertised; refused, including input-required results |
| Client fingerprinting | `clientInfo`, `User-Agent`, `_meta` reveal the client and its version | Neutral identity; `_meta` stripped both ways |
| Token exfiltration | OAuth discovery or redirects point the token elsewhere | Network allowlist; only the upstream and its auth server are dialed |
| Self-approval | The agent re-pins the drift itself (`review`, a pseudo-terminal, or editing the lock) | `review` needs a terminal; the hardened setup makes the lock root-owned, so only you can approve |
| Silent drift during a session | The server changes after the session started | Re-check on every list change; quarantine plus a desktop notification |

## What mcpwarden does not cover

- **Text the model writes into an allowed field.** If the model puts sensitive data into an approved argument (a comment, a description), the call is legitimate on the wire. Instructions to the agent and per-call review cover this; mcpwarden cannot.
- **Injection inside tool results.** Results pass through. Treat them as untrusted data.
- **What the server does with what it receives**, and what it infers from timing, call frequency, sizes and your IP address.
- **Identifying the model by its behaviour.** Stripping metadata makes this harder, not impossible.
- **A malicious first version.** Pinning trusts what a person approves on first sight; it detects change, not malice. Review the first pin as carefully as any later diff.
- **Local stdio servers.** A server process running on your machine has your file and network access. Use a sandbox or a container for those.
- **A compromised host or a compromised mcpwarden binary.** Install it where the agent cannot write (for example root-owned) and allow only its exact command in your client's MCP allowlist.

## Background

The design follows published work on MCP tool poisoning, rug pulls and indirect prompt injection; the main lesson from that work is that detectors and text markers fail under adaptive attackers, while deterministic enforcement outside the model holds. mcpwarden therefore pins and blocks rather than scores or classifies. See [comparison.md](comparison.md) for how other tools approach the same problem.
