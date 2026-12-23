# Divergences: magic

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6955 | ROM2 magic / a kept cast order through a flight that casts Teleport | - | `R2-ENGINE-1418`, `R2-ENGINE-1419` (High / Medium): the flight's spell body stores only the prepared command and keeps the order code. `R2-ENGINE-1923` (High / Medium): the cast at a cell stores prepared 9, `+0x14`, the spell `+0x30` and the cell `+0x3c`, the fields that hold an ordered cast's spell | The Teleport of a flight is written as the unit's cast order (`World.teleportEscape`), so the order the player gave before it is lost. A flight on foot keeps it | FIDELITY-DEBT | The original keeps the order code while the Teleport replaces its spell, so the ordered cast does not simply go on. What the unit does after the jump is not read | A run: order a cast at a far enemy, let the unit flee by Teleport, and read order `+0x50` and command `+8`, `+0x28`, `+0x30` and `+0x3c` before and after the jump | OPEN |
