# Divergences -- Second game roots -- scripts

3 row(s). Part of the split described in `docs/DIVERGENCES.md`: read that file first for what a row means, what each column holds, and how a row is found.

## Divergences

Implementation and researched ROM1 behaviour differ, or the owner ruled against a claim.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|

## Authored where research is silent

No promoted claim establishes the readers or meaning covered below.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5646 | ROM2 scripts / Give All to a full receiver | - | `R2-ENGINE-2344` and `R2-ENGINE-1748`: with the receiver's count at 1024 or above the giver gets an empty pack and the receiver keeps its own. That the count is of pack entries, and that the giver's items are lost, is Medium | The count is the receiver's pack entries, read once before the first item. At 1024 and above the giver's items leave the world and their saved objects are disposed | UNKNOWN | The engine must choose a count and an end for the items | A claim on the counted word, or on the items after the refusal | OPEN |
| DIV-5097 | ROM2 scripts / action 1 session counter at +0xc710 | Owner: do not invent a meaning for session counter +0xc710 | `R2-ENGINE-1450` (High): action 1 adds 1 to a session counter at +0xc710 and to register 902. `R2-SESSION-019` (High): the serialized session block is 10,374 bytes (registers, latches, raw spans, diplomacy, counters), which excludes +0xc710. No claim in `knowledge/` names a reader or meaning for +0xc710 | Action 1 (`ScriptInstantCounter`) adds 1 to register 902; the World neither keeps nor saves the separate session counter at +0xc710 | UNKNOWN | No published claim names any reader, effect or persistence for session +0xc710 | A claim identifying a reader or gameplay effect of session +0xc710 | OPEN |
| DIV-5510 | ROM2 scripts / a Player number at or past the relation width | Owner (story 1814): the width is game data, 50 in the first game and 70 in the second; name the behaviour above it | `R2-ENGINE-1794` (High): the session matrix cell M[a][b] is at stride 70. `R2-ENGINE-2073` (High): the session constructor zeroes 4,900 bytes and the join loops columns 1..69; no compare of a Player number with 70 is found. `R2-ENGINE-2070` (High): registration takes the lowest free number below 32, else a 16-bit counter plus 32, so a number past 69 is not excluded. `AI-DIPLO-004`: the first game's matrix is 50x50. No claim names what the original does with a Player number at or past 70 | In both games a Player number at or past the game's width is ignored: a relation write (script action 10, a blow, a load) changes nothing and a read answers 0; a purse, formation, retreat, automatic healing or casting write is refused and a read gives the default; a group value names no Player's group, so the first game's 4294967090 (Player 50) no longer does. A map's roster relation is built at the width of the game that starts it: a roster record at or past the width contributes nothing, and a map opened with no script is the first game's width. A second-game World's per-Player state from Player 50 on travels in its own byte form, written only when one value is not the default | UNKNOWN | The original's handling of a Player number past its matrix is not published; ignoring keeps every write inside the matrix | A claim naming the original's reader or writer of a Player number at or past 70 | OPEN |
