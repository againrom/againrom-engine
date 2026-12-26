# Divergences: saves original

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1877 | Fire Ball / actor aim and burnt ground across SAVE | - | `MAGIC-245`, `MAGIC-723` and `SAV-1155` show a book shot at a size-two ogre saved at cell 33,40 with fine 128,128 and count 5. LOAD continued the count until the blast. A direct actor target uses the adjusted point of `MAGIC-449`. `MAGIC-948` places blackening at burst phase 8 and finds no saved view table | A book click uses the cell centre. The transport writes its remaining count to ST4C and restores it. Direct actor shots use the footprint side and the actor position. The world records scorched cells at the blast, before the view blackens them. A custom radius expands into fixed three by three bursts | UNKNOWN | The saved click confirms the cell branch only. The size source for direct actor aim remains assumed. An early LOAD can show black ground immediately | Compare a saved shot with a direct wide actor target and a LOAD before phase 8 | OPEN |
