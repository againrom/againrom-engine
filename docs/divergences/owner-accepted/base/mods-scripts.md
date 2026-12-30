# Divergences: mods scripts

State: owner accepted. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-8000 | mods / clear a passage during pursuit | A computer band finishes a fallen ally that blocks the way | MOVE-641 and R2-ENGINE-7570 describe the cells a fall can block. Deliberate clearing in either game remains unknown | In both games on_clear_path can allow one computer fighter to strike a fallen ally or enemy that alone blocks the next step. Each fall allows up to ten attempts. An allied blow preserves relations and prior credit | DEVIATION | A mod chooses whether to risk losing a unit that could still be healed | None | ACCEPTED |
| DIV-7999 | mods / a mage stops to help between steps | Owner wants a walking mage to stop to help and forbids casting on the move (DIV-3191) | No claim for this mod interface in either game | In both games on_walk_cast may choose support for a human party mage at the centre of an intermediate cell. The normal cast holds the walk through recovery. The next pause requires another step | DEVIATION | A mod can opt in without changing the ordinary cast decision (DIV-7886) | None | ACCEPTED |
