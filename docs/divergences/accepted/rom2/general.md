# Divergences: general

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7787 | REG / short text read as a list of 32-bit integers | - | `R2-ENGINE-7640` (High): a text value of size 0 or 1 is an empty list; one of 2 or 5 bytes ends the program | An empty list for size 0 and 1, no value for a longer text; the game goes on | DEVIATION | Such a file harms the player alone; no shipped file holds one | A file of a mod needs the stop | ACCEPTED |
