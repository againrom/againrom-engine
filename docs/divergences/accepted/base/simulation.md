# Divergences: simulation

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7334 | LOAD of two scrolls in one wind-up | An original failure must not end play | SAV-2226 and R2-ENGINE-7684 (High for stores, Medium across steps) separate the running Spell, held item and command Spell. No real file was seen with both Spell records | A resolved running Spell continues without its lost item, with zero item power where none is recorded. Only the detached second item can be held. A missing Spell in the overlap gives no cast for that key. SAVE writes distinct keys without inventing Spell records and keeps the casts in the continuation | FIDELITY-DEBT | The first step with missing keys and the lost scroll power remain unobserved | Observe both keys, the item and the first step after loading a two-scroll file in each game | OPEN |
