# Divergences: magic

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-8051 | ROM2 magic / what an armed scroll of the pack holds when the pack changes before the click | - | `R2-ENGINE-7950` (High / Medium / Unknown): the place in the pack is armed, not the scroll. When it has gone, the click takes one of whatever lies at that place in the pack of the person chosen then: another scroll is cast, any other thing is lost without a cast, past the last one nothing happens | The scroll itself is armed. The click casts it only while it lies at its place; else nothing is cast, nothing is taken and the aim is dropped (`useScroll`, `pkg/game/consumables.go`) | DEVIATION | The original can destroy a thing the player did not choose: a fault nobody misses | A player wants the original loss | OPEN |
