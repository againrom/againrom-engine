# Divergences: mods scripts

State: owner accepted. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7999 | mods / a mage stops to help between steps | Owner wants a walking mage to stop to help and forbids casting on the move (DIV-3191) | No claim for this mod interface in either game | In both games on_walk_cast may choose support for a human party mage at the centre of an intermediate cell. The normal cast holds the walk through recovery. The next pause requires another step | DEVIATION | A mod can opt in without changing the ordinary cast decision (DIV-7886) | None | ACCEPTED |
