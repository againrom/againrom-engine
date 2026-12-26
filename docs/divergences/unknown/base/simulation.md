# Divergences: simulation

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3470 | simulation / arrival at a vanished sack | The walker finishes the crossing and never waits forever at a blocked cell | In ROM1 the group pass admits action 2 before the executor on phase 6. Otherwise the walk tail can acquire a victim first (`AI-645`, `AI-1092`, `AI-1380`, Medium for the order). The original arrival phases in play and the blocked cell case remain Unknown | Both games use that order after the walker reaches the cell centre. An empty action completes on the next step. A walker stopped short of the cell ends the order at rest. The ROM2 order is assumed | UNKNOWN | The claims compose the ROM1 calls without a trace across all arrival phases or a ROM2 counterpart | Trace both games across all 16 arrival phases and with the cell occupied | OPEN |
