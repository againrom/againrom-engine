# Divergences: multiplayer

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7332 | simulation / second game: the line of a host about a pick-up that found no sack | - | None: no claim on the second game was found for the words `Sack not found` or for a refused pick-up. `TEXT-137`, `ITEM-250` (High / Medium) are of the first game: a refused pick-up starts no action and sends nothing, and its line shows on the host console alone, not in a campaign (Medium); the unit has already moved to a new group | The host of the second game sees the first game's grey line for 30 seconds (`postNoSack`, `pkg/game/world.go`) | UNKNOWN | One line for the host alone; the order starts no action in the first game, though the unit leaves its group there (`ITEM-250`) | A claim on the second game's refusal of the pick-up order | OPEN |
