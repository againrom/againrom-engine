# Divergences: simulation

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7293 | simulation / a blow at or by a unit without an owner, both games | - | `UNIT-676` (High / Medium): the strike returns at once when the owner of the victim or of the attacker is null, with no damage and no award. `R2-ASSET-314`: every placed unit of the maps of the second game names a player of its map | The blow lands. No unit placed on a shipped map lacks an owner (0 of 3991 units on 34 maps of the Russian first game, 0 of 8094 on 38 of the English) | FIDELITY-DEBT | Only a map of a maker can hold such a unit, and there a unit without an owner can be fought | A map or a script that makes a unit without an owner on purpose | OPEN |
| DIV-7295 | simulation / a cast, a scroll or the use of a building ordered to a petrified unit, both games | - | `AI-513` (High / Medium): a stored order of any kind waits while the stone holds and is read when it ends; `R2-ENGINE-2310` (High / Medium) gives it for the walk of the second game | A walk, a pick-up and an attack wait; a cast from the book, a scroll and the use of a building are refused | FIDELITY-DEBT | These three are admitted and started in one step here; a waiting one needs the order of `DIV-7257` first | With `DIV-7257`: the setter stores the order, and the unit reads it when it is free | OPEN |
