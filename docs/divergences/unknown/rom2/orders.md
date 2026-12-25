# Divergences: ROM2 orders

State: unknown, research absent or insufficient. Game: the second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7569 | ROM2 simulation / the second cell of a unit felled in a step | - | Not read for the second game. First game: `MOVE-641` (High / Medium), the body keeps both cells of the step closed until its teardown | The second game frees the other cell of the step at the fall (`bodyKeepsStep`, `pkg/sim/gameprofile.go`); the first game follows the claim | UNKNOWN | The second game's felled step is not read | A reading of the claim of a felled unit in the second game | OPEN |
