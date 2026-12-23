# Divergences: saves

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7015 | original LOAD / what a body below the last decay stage still holds | - | `ITEM-DEATH-012`, `ITEM-CORPSE-034`, `R2-ENGINE-1864`: death takes the equipment off and drops the container; a weapon that does not drop stays on the body. `ITEM-386` (High / Medium): the first game's body holds an empty pack, and script checks 12, 16 and 17, script item actions, SAVE and the destructor read it; only a script was found to put an item in it. No claim names a reader of the weapon word of a body | The items a loaded body record holds are kept as passive contents: SAVE writes them back and nothing in play reads them. A body of the second game that holds Effects is still refused | UNKNOWN | Who reads the weapon word of a body is not known, nor what the second game does with the contents of one | A claim names a reader of a body's weapon word, or of the contents of a second-game body | OPEN |
