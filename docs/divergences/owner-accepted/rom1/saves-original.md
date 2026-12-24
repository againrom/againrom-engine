# Divergences: saves original

State: owner accepted. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-803 | original SAV / current Player purses | Preserve each Player's money through original LOAD, gameplay and native SAVE/LOAD. Owner (board): keep; no player sees it | `SAV-PLAYER-028` and `SAV-OBF-029`: each Player holds its own Money word. `SAV-1821` (High): two Players with one key stay two records in file order, each with its own Money; the money opcode pays the last with an equal `+0x08`, a command takes the first with an equal `+0x04` | The World keeps one purse for each slot. A Player record that is alone in its slot takes that purse. Where two records of a loaded file share a slot, or a record's slot is outside the World's, no such record takes a purse: each keeps the Money word of the file and nothing in play changes it. The original keeps a purse in each Player object | DEVIATION | No shipped map or save read holds two Players of one slot, and a purse for each Player object is new saved state | None | ACCEPTED |
