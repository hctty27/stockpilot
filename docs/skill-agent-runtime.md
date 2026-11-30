# Skill / Agent Runtime

## Runtime v1 scope

The Skill runtime is an additive layer inside the existing `multi` and `multi_tools` report pipeline. It does not replace the five domain Agents, deterministic `strategy_snapshot`, or final report model.

### Execution pipeline

1. Build the normal report evidence snapshot and deterministic StrategySnapshot.
2. Run the existing technical, fundamental, market-flow, intelligence, and risk Agents.
3. Detect the quant regime and route up to four enabled Skills.
4. Check each Skill's required evidence. Missing evidence creates a diagnostic and skips that Skill.
5. Execute selected Skills with isolated read-only evidence maps, bounded concurrency, and per-Skill deadlines.
6. Strictly validate the JSON opinion and partition valid opinions from failed/invalid diagnostics.
7. Synthesize only valid opinions, preserving route order and supporting/opposing attribution.
8. Apply the high-conflict guard before the final report is accepted.
9. Persist the full trace inside the existing report JSON.

### Skill definition contract

Built-in and custom Skill definitions use YAML with these fields:

- `name`: unique lowercase identifier.
- `version`, `display_name`, `description`, `category`.
- `enabled`, `user_invocable`, `default_active`, `default_router`, `default_priority`.
- `market_regimes` and `aliases`.
- `required_evidence`: allowlisted evidence sections only.
- `instructions`: operator-authored strategy criteria.

Unknown YAML fields are rejected. Each file is limited to 64 KiB; custom directories are limited to 100 YAML files. Invalid custom definitions are skipped with diagnostics; built-in definitions remain available. A custom Skill with the same ID overrides a built-in Skill. Duplicate custom IDs are rejected deterministically. This is a restricted StockPilot YAML contract, not a drop-in parser for upstream Skill bundles; upstream-specific core rules and tool declarations need explicit conversion.

### Opinion contract

A Skill Agent must return exactly one JSON object:

```json
{
  "skill_id": "bull_trend",
  "signal": "buy",
  "confidence": 0.75,
  "summary": "...",
  "evidence": ["..."],
  "risks": ["..."]
}
```

Canonical signal values are `strong_buy`, `buy`, `hold`, `sell`, and `strong_sell`. Confidence must be finite and within `[0,1]`; summary is required and limited to 600 characters; evidence and risks are limited to six items each and 300 characters per item. Unknown fields, trailing JSON, mismatched Skill IDs, invalid confidence, and invalid signals are rejected.

Failed, timed-out, missing-evidence, or invalid Skill opinions are diagnostics, not neutral votes. They never become `hold` evidence by default.

### Routing and execution defaults

- Maximum selected Skills: 4 (`AGENT_SKILL_MAX`, range 1–4).
- Maximum concurrency: 3 (`AGENT_SKILL_CONCURRENCY`, range 1–4).
- Per-Skill timeout: 12 seconds (`AGENT_SKILL_AGENT_TIMEOUT_S`, range 5–20).
- Total multi-Agent + Skill stage budget: 55 seconds, subject to the parent analysis deadline.
- Custom definitions: optional `AGENT_SKILL_DIR` directory mounted read-only into the container.

The router uses the current deterministic quant regime as its input. Regime matching is preferred; remaining slots are filled from the default router list in priority order. The current Web UI does not yet expose explicit per-report Skill selection or custom Skill editing.

### Synthesis semantics

Signal scores are `strong_buy=5, buy=4, hold=3, sell=2, strong_sell=1`. Confidence is the weight. Missing or invalid opinions are excluded; no zero-value placeholder is inserted.

- Fewer than two valid opinions or zero total confidence produces `insufficient` and `hold`.
- Any simultaneous bullish and bearish valid opinions produces `conflict`; the Skill final signal is conservatively set to `hold`.
- High conflict is assigned when both sides have at least one opinion with confidence ≥ 0.7. High conflict forces the final five-day model forecast to `uncertain`.
- Supporting and opposing opinions are retained separately. Consensus level is a deterministic descriptive label, not a win rate or return probability.

The deterministic StrategySnapshot remains authoritative for rule-based signals. Skill synthesis is an additional LLM opinion surface and cannot overwrite it.

## Explicit non-goals in Runtime v1

- No automatic broker connection, order placement, or trading.
- No arbitrary shell, file, network, or account tools for Skills.
- No LLM ranking of the full-market screening candidate list.
- No mediator, self-review, revision projection, or multi-round deliberation yet.
- No Skill outcome table, hit-rate ranking, or adaptive runtime weight feedback.
- No Skill management API or Web editor.

## Follow-up phases

1. **Baseline hardening:** shared evidence-chain semantics, invalid-opinion diagnostics, deterministic renderers, and counterexample tests.
2. **Mediator v0 / v1:** structured conflict agenda, bounded mediator output, strict schema validation, and fail-closed fallback.
3. **Self-review v2:** only conflicting Skills may review their own evidence; invalid revisions fall back to baseline.
4. **Revision projection v3:** preview revised synthesis without overwriting authoritative base signal.
5. **Multi-round v4:** configurable bounded rounds with round history and rollback to last validated result.
6. **Outcome feedback:** immutable skill-opinion samples/outcomes, horizon-specific sample thresholds, and only then bounded weight feedback.