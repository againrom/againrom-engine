# Divergences: town

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7398 | town shop / random counts of plain arms, first game | - | `SHOP-468` (High) places the count draws by shape after the shelf draw and sort. A shared generator for the draws remains an inference | A separate generator seeded from the shop draws the counts by shape | FIDELITY-DEBT | A shared generator would change subsequent draws for existing seeds | Compare the random sequence with the original for the same seed | ACCEPTED |
