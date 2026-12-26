# Divergences: inventory

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7700 | inventory / mission pack places past 65,535 | Mod values beyond the original fields must work | Original play with more than 65,536 distinct pack cells is unverified | At zero-based place 65,536 the mission drop and scroll commands cannot address the item. A marked order that finds its item there does nothing. The first visible cell for pickup and the destination for taking an item off still wrap to 0 there. A stack count is independent of its place. | UNKNOWN | The command, pack scroll base and saved scroll cast use a word for the place. Reachability in shipped missions is unverified. | Carry the full place through the commands, insertion and saved casts. Check a drop, a read, a pickup and a take-off across the boundary and through SAVE and LOAD. | OPEN |
