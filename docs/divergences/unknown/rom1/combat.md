# Divergences: combat

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5266 | AI / the defender's cover and a flying hostile | Owner: «исследовать если не знаем и внедрить» | `AI-1260` (High / Medium): cover reads the ground slot of a cell record alone, and placement puts a unit of domain 3 in the air slot, so the flier branch matches only a unit placed on the ground that answers domain 3 at the cover pass. Whether a unit's domain changes after placement is not read. A downed body is a candidate until -10, as built | `coverEngage` lists every hostile flier in the square and prefers it, unless the protected unit's reach is below 2 | UNKNOWN | The slot is read; whether a unit in the ground slot can answer domain 3 is not | Which routines write the domain byte of an actor after it was placed on the map, and does the placement of an actor already on the map move it to the other slot? | OPEN |
