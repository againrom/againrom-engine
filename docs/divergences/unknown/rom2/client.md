# Divergences: client

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7776 | second game / loaded Fire Ball | - | `MAGIC-909` establishes the first game. The first burn step of the second game after a LOAD of a SAVE made in the burst is not in a claim yet | Both games include the last tile of the first row when the loaded burst blackens the corner | UNKNOWN | Shared burst rules | Take the claim of the run that loads such a SAVE | OPEN |
