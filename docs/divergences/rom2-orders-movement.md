# Divergences -- Second game orders -- movement

Part of the split described in `docs/DIVERGENCES.md`: read that file first for what a row means, what each column holds, and how a row is found. The columns follow `docs/DIVERGENCES.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5925 | ROM2 movement / a unit whose RotationSpeed is 0 | - | `R2-ENGINE-3004` (High): the EN turn routine divides by RotationSpeed for a turn over 32 facing units with no zero guard and no exception frame; a turn within 32 snaps. `R2-ENGINE-3155` (High): RotationSpeed 0 written into three heroes by a memory write, then a move order, raised the integer divide fault at that divide and the process ended with code 0xC0000094. Whether a shipped table or a save can hold 0 is not read | A unit whose RotationSpeed is 0 faces its desired heading at once for any arc and the order goes on (`turnStep`, `requestFacing`); the engine never faults | DEVIATION | A process fault is no game rule: the original ends the program on the order, and the engine keeps the player's session running | A claim that a shipped Units row, a save or an effect gives RotationSpeed 0 in play | OPEN |
