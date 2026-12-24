# Divergences: town

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7218 | ROM2 towns / `tips=N` in a town dialogue | - | `R2-ENGINE-309` (High): when a dialogue with a nonzero `tips=` ends and Tips are on, the panel with section `#tipsN` of the current text pool, `town.txt` in a town, is added to the mission view. No claim says whether that view is seen over a town. `R2-ASSET-080` (High): no shipped dialogue has the tag | A mission dialogue opens the panel. A town dialogue reads the value and opens nothing | UNKNOWN | What the player sees in a town is not established, and no installed text meets it | A run of the original with `tips=1` added to a town dialogue | OPEN |
