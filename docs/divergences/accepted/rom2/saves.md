# Divergences: saves

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7776 | ROM2 SAV / a LOAD of a mission saved in the burst of a Fire Ball | - | `R2-ENGINE-7664` (High / Medium): the first update after the LOAD takes the cell (0, 0) and writes nine tile words round it without a test of the index; five of them lie in the map, the last tile of the first row among them, four before it. One LOAD of six of one file ended the program. `MAGIC-909`: the first game marks the same corner | The five cells of the map are blackened as in the original; nothing is read or written outside the map, and the LOAD always goes on | DEVIATION | A fault of the original is not a rule of play | The player sees a difference at the corner of the map | ACCEPTED |
