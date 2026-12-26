# Divergences: combat

State: owner accepted. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-4913 | ROM2 blow / attack kind 2 in a creature row | Owner decision (board) to keep refusing kind 2 | `R2-ENGINE-3037` (EN and RU) and `R2-ENGINE-3204` (EN run) give a kind-2 row the negated damage bytes as magic damage with no school. Resistance does not reduce it | The creature row reader refuses attack kind 2 | FIDELITY-DEBT | No installed row carries kind 2 (`R2-ASSET-343`), so mod rows alone meet the refusal | None | ACCEPTED |
| DIV-7077 | ROM2 blow / a creature weapon whose sum the pair code cannot state | Owner: what does not fit the original is not pushed into it, we go over to SAVX; this holds for any excess | `R2-ENGINE-5881` (High): the weapon adds its two bytes to the coded pair modulo 256, so a sum past a byte wraps and a raw base lifted to 128 is read as coded. None of the 97 installed rows with a weapon reaches either | Where the sum would pass a byte or turn a raw base into a coded one, or the row or weapon number does not fit a byte, the creature keeps the whole decoded sum and its save is `.savx`. Every other melee weapon enters the pair as the original adds it | DEVIATION | Only a mod reaches it | None | ACCEPTED |
