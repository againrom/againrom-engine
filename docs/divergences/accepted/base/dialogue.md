# Divergences: dialogue

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7608 | dialogue / the man's and woman's lines of a mod mission played without the starting hero, both games | - | `DLG-TAGARM-027` (High): the four `iam*` arms test the player's own hero. `PARTY-GATE-013` (High): the first game admits nobody to a mission without his hero, so no claim says whom the arms test when he is not on the map. | In a guest mission the `iam*` arms of an event text ask the character who plays the map; the replies of a mod's dialogue and the sex and class of the hero speakers follow the starting hero who waits. | DEVIATION | A mod's mission the original cannot run; a line written for the companion who plays is shown, as through 0.180.1. | A claim or an owner ruling naming the subject for a hero who is not on the map. | OPEN |
