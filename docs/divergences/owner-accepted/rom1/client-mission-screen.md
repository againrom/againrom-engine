# Divergences: client mission screen

State: owner accepted. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7049 | client / saving place outside a multiplayer session, first game | Owner (board): keep; no player sees it | `SESS-248` (High / Medium): in a campaign mission the use still exports the hero to memory and can post string 203, and writes no character file. `MENU-564` (High / Medium): the number 30000 passed with the line is milliseconds, and the line is grey | In a campaign mission the use of a saving place does nothing: no file and no line. On a multiplayer map the line stands thirty seconds in grey, and every player who plays, the host too, reads it also at his entry and at his hero's death (`MENU-564`); a joined player of the second game reads it at the death | DEVIATION | A line that says the character is saved, with nothing saved, would mislead. The campaign keeps its hero in the SAVE | A campaign map with a saving place | ACCEPTED |
