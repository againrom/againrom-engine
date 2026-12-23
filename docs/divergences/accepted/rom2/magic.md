# Divergences: magic

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6955 | ROM2 magic / a kept cast order through a flight that casts Teleport | - | `R2-ENGINE-1418`, `R2-ENGINE-1419` (High / Medium): the flight's spell body stores only the prepared command and keeps the order | The Teleport of a flight is written as the unit's cast order (`World.teleportEscape`), so the order the player gave before it is lost. A flight on foot keeps it | FIDELITY-DEBT | The build has one booked cast for each unit, and the Teleport takes its place | Keep the ordered cast beside the flight's Teleport | OPEN |
