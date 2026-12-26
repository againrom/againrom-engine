# Divergences: client

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7709 | ROM2 spell pictures / boundary sheet on special draws | - | `SPR256-191` (High) excludes the boundary sheet on first-game pictures 34, 36, 51, 60 and standing areas. `R2-ENGINE-5554` reads the second sheet at the ordinary effect draw. Neither it nor `R2-ENGINE-6176` establishes the second sheet calls on each special arm | Standing areas and pictures 28, 30, 23 and 54 use the base alone in the second game | UNKNOWN | The corresponding arms follow the first game pending a reading of the second | Trace both sheet getters on the four special pictures and the standing area draw in the second game | OPEN |
