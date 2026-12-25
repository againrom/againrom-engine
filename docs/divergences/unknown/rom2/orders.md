# Divergences: ROM2 orders

State: unknown, research absent or insufficient. Game: the second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7531 | ROM2 orders / the Group of a unit walking to a sack | - | `R2-ENGINE-1626` gives the unit order 2 and the cell and states nothing of the Group. First game: `AI-1223` (High / Medium), a new Group of order 0 | The second game puts the walker into a Move Group, order 4, and a SAVE made during the walk holds it (`pickupMoveGroup`, `pkg/sim/gameprofile.go`); the first game follows `AI-1223` | UNKNOWN | The second game's Group order is not read | A reading of the Group the second game builds for a pickup | OPEN |
| DIV-7532 | ROM2 orders / a script attack on a unit already dead | - | Not read for the second game. First game: `TRIG-GRPARM-047` (High / Medium), the group stops and each member acquires near its place | The second game keeps the group on its former order (`deadVictimRefused`, `pkg/sim/gameprofile.go`); the first game follows the claim | UNKNOWN | The arm of the second game is not read for a dead victim | A reading of that arm | OPEN |
| DIV-7569 | ROM2 simulation / the second cell of a unit felled in a step | - | Not read for the second game. First game: `MOVE-641` (High / Medium), the body keeps both cells of the step closed until its teardown | The second game frees the other cell of the step at the fall (`bodyKeepsStep`, `pkg/sim/gameprofile.go`); the first game follows the claim | UNKNOWN | The second game's felled step is not read | A reading of the claim of a felled unit in the second game | OPEN |
