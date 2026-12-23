# Divergences: combat

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5336 | ROM2 format / static clause boundaries and cross-step evaluation order | - | `R2-ENGINE-4980` (High / Medium, EN; RU in part): on tick phase 6 the recount and the script run first, then per group its programme arm and at once that group's own flee or back-off; then the queued commands are drained; then the actors step, each with its effects before its order | Second-game Worlds keep the shared step order: commands, casts and effects, then the phase 6 group pass with the withdrawal pass after all arms, then the area pass, then the actors | FIDELITY-DEBT | The order is read and the build differs. Moving the pass shifts the tick of support casts, script casts and effects | The second game's tick in the order of `R2-ENGINE-4980` | OPEN |
