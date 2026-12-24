# Divergences: audio

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2040 | map voices / a speaker draw of 32767 | - | `VIDEO-068`: the index is the draw times n over 0x7fff, so a draw of 32767 names the slot one past the last member; the content of that slot is Unknown (the executed stub returned 0). `UNIT-722` (High / Unknown): speaker chooser: a draw of 32767 reads one past the array: outside the block when the member count equals a block capacity (1, 5, 9, 13 and so on), else a never-cleared spare cell; used as a unit untested. Value Unknown. `UNIT-734` (High for the place; Unknown for the value): the cell lies in the spare bytes of the list's own heap block; the chooser and the pool never write it, so it holds what an earlier owner of the block left there | A draw of 32767 picks nobody: the reply is silent and the reader's draw is not taken, which is the executed stub's result. One draw in 32768 is silent | UNKNOWN | The original uses the word one past the list as a unit without a test. The word is residue of an earlier allocation; its value is not known | A run that reads the word one past the list | OPEN |
