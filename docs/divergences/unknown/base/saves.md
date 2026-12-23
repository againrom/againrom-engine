# Divergences: saves

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7015 | original LOAD / what a body below the last decay stage still holds | - | `ITEM-DEATH-012`, `ITEM-CORPSE-034`, `R2-ENGINE-1864`: death takes the equipment off and drops the container; a weapon that does not drop stays on the body. No claim names a later reader of what stays | The items a loaded body record holds are kept as passive contents: SAVE writes them back and nothing in play reads them. A body of the second game that holds Effects is still refused | UNKNOWN | No claim states what the running game does with the contents of a body | A claim names a reader of the contents of a body | OPEN |
