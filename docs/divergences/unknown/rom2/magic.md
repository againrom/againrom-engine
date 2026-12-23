# Divergences: magic

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7134 | magic / two timed potions in the second game | None | `R2-ENGINE-1164` (High): a repeat of one identity keeps the larger strength and the larger time. `R2-ENGINE-1169` (Medium): shipped timed potions keep identity 0 and so meet each other | A second timed potion keeps the running kind and leaves the larger strength and the larger time | UNKNOWN | No shipped potion was followed from its row to the drink | A run: drink Fighter Bonus, then Health Regeneration, and watch the health | OPEN |
