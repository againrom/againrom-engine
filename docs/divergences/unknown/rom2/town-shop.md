# Divergences: town shop

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-4619 | ROM2 creature death / order of a generated list containing books or magic items | - | `R2-ENGINE-940`, `R2-ENGINE-5019` (Medium, one EN launch). Four deaths of the Dragon on mission 10 with drops enabled by a memory write gave list lengths 74, 66, 88, 83 and indices 16, 17, 35, 14. The three lists read in full contained types 2, 3 and 5. The selected item matched the indexed entry in each. The comparator read a stale stack slot, zero in 58 of 129 comparisons and positive in 71. Only the fourth death, moved to an open cell, left a sack (`R2-ENGINE-2910`) | `secondshop.Tables.sortFill` keeps draw order for lists containing a book or magic item. The death roll takes the entry at the drawn index | UNKNOWN | The observed indices do not establish draw order. A different order can change the item at the same index | Compare the list before and after sorting and identify what sets the stale slot for each comparison | OPEN |
