# Divergences: dialogue

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2716 | mission tip popup / an open tip across a town visit | — | `SESS-259`, `SESS-309` (High / Medium), `SESS-308` (Medium): nothing found deletes the open tip at SAVE, at LOAD or at a mission's end; it stays over the menus and into the next mission, and is gone on the main menu. Whether it is still there after a town between two missions was not seen Second game: `R2-ENGINE-5753` (High / Medium): only the tip's Close button and the next tip message delete it, no LOAD and no mission end was found to | In both games the open tip goes over to the next mission at a LOAD and at a mission change with no town between, with the pack strip, the spell book and the selection as `SESS-308` saw. A town between two missions drops it | UNKNOWN | By the claims a tip would come back after the town. No run shows it | One run of the first game: win a mission with the tip open, visit the town, enter the next mission and look for the tip | OPEN |
