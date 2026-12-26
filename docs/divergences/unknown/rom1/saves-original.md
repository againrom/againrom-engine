# Divergences: saves original

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1877 | Fire Ball / burnt ground across SAVE | - | `SAV-1155`, `MAGIC-449` and `ANIM-114` (High / Medium): a ball saved in flight bursts after LOAD, the flames follow 4 ticks later and the ground 8 ticks later. `MAGIC-948` places blackening at burst phase 8 and finds no saved view table. A LOAD between the burst and phase 8 is not observed | The world records scorched cells at the blast, before the view blackens them. A custom radius expands into fixed three by three bursts | UNKNOWN | An early LOAD can show black ground at once | Compare a LOAD made between the burst and phase 8 | OPEN |
