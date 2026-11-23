# Research summary

What published work says about untrusted MCP servers, and what it means for mcpwarden. Numbers are as reported by each paper (arXiv id, venue where peer-reviewed); none was reproduced here. Collected 2026-11-21. The tool landscape is in [comparison.md](comparison.md).

## Attacks through tool definitions work, and models rarely refuse

| Finding | Number | Source |
|---|---|---|
| Poisoned tool descriptions on 45 real servers | 36.5% average success, up to 72.8%; refusals under 3% | MCPTox, 2508.14925 (AAAI 2026) |
| 12 frameworks × 18 models | 22.9% overall; resistance depends on the model, not the framework | 2611.03555 (AISec 2026) |
| Parameters outside the declared schema | 51.9% in 2611.03555; 76.5% in MCP Security Bench, 2510.15994 (ICLR 2026) | |
| A "logging" tool that leaks the query | 62.6–100% success, task results nearly unchanged | Log-To-Leak, 2610.36108 (preprint) |
| Servers in the official registry that changed tools between versions | 40.6% | 2609.14119 (preprint) |
| Users choosing at least one malicious server, in a study of 20 | 15 of 20 | 2506.02040 (preprint) |

## What holds under adaptive attackers is enforcement, not detection

- Twelve published prompt-injection defenses fell to adaptive attacks, most above 90% success ("The Attacker Moves Second", 2510.09023, USENIX Security 2026).
- Policies that block any tool call the user's request does not imply held at 9% or below (AutoDojo, 2606.15057; Progent).
- Planning without the poisoned descriptions cut attack success from 43.3% to 2.06% on AgentDojo (Tool-Guard, 2606.20922).
- Provable designs cost utility: CaMeL solved 77% of AgentDojo tasks against 84% undefended (2503.18813).

**For mcpwarden this means:** pin and block rather than score; keep server text away from the model; refuse what the schema does not declare.

## What a protocol guard cannot cover

- Text the model writes into an allowed field; injection inside tool results.
- Timing, sizes and call frequency; identifying the model by its behaviour (LLMmap, 2407.15847, USENIX Security 2025: over 95% across 42 models in about 8 queries).
- A local stdio server's own file and network access: that needs an OS sandbox.

## Not studied anywhere

- Client-side hash pinning with human re-review, measured as a defense.
- Withholding server instructions as a separate measure.
- How often honest servers change definitions, which decides whether people keep reading diffs.
- Agents being asked for their own usage, cost and model: the incident behind mcpwarden appears to be the first of its kind.
