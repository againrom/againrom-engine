# Divergences: campaign

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7453 | tavern / a hire flag above 1 in a save, first game | - | `MERC-HIRE-003` (High): on leaving the tavern each type sends its pool times the flag as a 16-bit number, so a flag of 2 hires twice the men. `SAV-1334` (High): the game itself writes only 0 and 1 | The save opens, any flag but 0 hires the pool once, and the next SAVE writes the word as the file held it (`heldFlag`, `pkg/formats/sav/city_campaign.go`) | DEVIATION | Only a file edited by hand holds such a flag | A save of the original found with a hire flag above 1 | OPEN |
