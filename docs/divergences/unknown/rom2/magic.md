# Divergences: magic

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3101 | ROM2 magic / the chain arm's counter start and the held marks' arm without a target | Owner: in the second game a spell shows and sounds as the original's instead of borrowing the first-game row with the same id | `R2-ENGINE-4705` (High): the 0x8b arm starts its effect at counter -1. `R2-ENGINE-447` (High): the arm of pictures 16, 20, 24, 34, 44, 46, 48, 50, 62, 64 and 66 follows the target unit with frame = counter. What that arm writes when the target is no client unit is unread, and so is the counter the non-unit chain arm stores for picture 30 | The eleven pictures write no position without a target and their frame goes on with the counter, as in the first game (`UNIT-559`). The chain of a script cast starts at counter -1 | UNKNOWN | The two arms are unread; the first game's rule is taken | A read of the update arm EN `L2.03740` without a target, and of the client arm that builds picture 30 for a caster that is no unit | OPEN |
