# Divergences: town

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7398 | town shop / random counts of plain arms, first game | - | `SHOP-468` (High) places the count draws by shape after the shelf draw and sort. A shared generator for the draws remains an inference | A separate generator seeded from the shop draws the counts by shape | FIDELITY-DEBT | A shared generator would change subsequent draws for existing seeds | Compare the random sequence with the original for the same seed | ACCEPTED |
| DIV-7483 | tavern / the purse shown on a second visit with a squad hired | - | `PARTY-043` (High / Medium): the price of a hire is taken when the player leaves the tavern and given back when he enters it, so on the next visit the purse shows the sum before the hire until he leaves again | The price is taken at the press on Hire and stays taken; a dismissal gives it back (`hireDeal.run`, `pkg/game/hire.go`) | DEVIATION | The shown purse is the money the player can spend; what he pays in all is the same | A path is found on which the two pay a different sum | OPEN |
