# Divergences: presentation

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-407 | client / the success panel after a LOAD when two win actions ran | — | `MENU-388` (High / Medium): after a LOAD the original shows the success panel again when the win counter is 1, seen in play by `SESS-307`; a counter of 2 or more sends nothing, and two win actions in one trigger pass give that. Which shipped mission does so is not stated. `SESS-307`, amended by an EN run: mission 10 won, Continue, SAVE and LOAD show the panel again within 3 s of the LOAD | A loaded won world shows the panel before the first tick, whatever the counter | UNKNOWN | With a counter of 1 the two agree, and the run shows it. What a counter of 2 or more shows was not seen; without the panel the Victory button would stay shut too (`MENU-388`, Medium) | Run, first game: win mission 10 in play, press Continue, stay until the win condition fires again, SAVE, LOAD, read the win counter and look for the panel | OPEN |
