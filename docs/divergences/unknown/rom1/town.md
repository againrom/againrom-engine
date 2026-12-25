# Divergences: town

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7551 | town shop / the place a thing takes when let go on the pack strip off its cells | - | `SHOP-204` (High / Medium): the strip takes a release anywhere in its rectangle and the cells alone give the insertion index; no card states the index of a release off them | A pack item and a thing from the figure go to the end of the pack (`packDropStack`, `packWornPlace`); a thing from the table goes back as from a cell | UNKNOWN | The index is not read | A reading of the strip's release off its cells | OPEN |
