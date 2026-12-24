# Divergences: simulation

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7122 | map load, both games / a unit whose class no definition answers | - | `UNIT-LOAD-159` (High / Medium): the lookup answers row 0 on a miss; what that row then gives, and whether such a unit is admitted, is Unknown. `R2-ENGINE-1290` (Medium): a miss builds the unit from row 0. `UNIT-LOAD-159`, `R2-ENGINE-2283`: a unit whose built word `+0x0e` is 0 is skipped | The unit is not placed; its facing is drawn, and the map check says so. In the first game a person whose row is not found is kept, because his row is composed at the start | UNKNOWN | An inference: row 0 is nameless and empty in all four installs, so the word is taken to stay 0. No shipped map holds the case | Either game: a map with one unit of class 200/1 in the open; does anything stand there, and does the log name it | OPEN |
