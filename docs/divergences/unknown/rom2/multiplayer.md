# Divergences: multiplayer

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7332 | simulation / second game: the line of a host about a pick-up that found no sack | - | None: no claim on the second game was found for the words `Sack not found` or for a refused pick-up. `TEXT-137`, `ITEM-250` (High / Medium) are of the first game | The host of the second game sees the first game's grey line for 30 seconds (`postNoSack`, `pkg/game/world.go`) | UNKNOWN | One line for the host alone; the order does nothing in both games | A claim on the second game's refusal of the pick-up order | OPEN |
