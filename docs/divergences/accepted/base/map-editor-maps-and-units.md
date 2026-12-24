# Divergences: map editor maps and units

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7184 | maps / a tile, height or object record of another size than the map's cells | - | `R2-ENGINE-1338` (High / Medium, second game): type 1 is read as 2*W*H bytes, type 2 by its own size, type 3 by type 2's size; no read is tested and no arm seeks to the record's end. `ALM-TILEMAIN-121` (High, first game): type 1 asks for 2*W*H bytes | The game reads the planes so. It takes the next record where the size in the record header puts it, where the original takes it where its last read ended. Cells a short type-2 plane lacks are 0; a plane that reads past the file refuses the map. The map editor and the check of a mod's map refuse any such record | FIDELITY-DEBT | What the original holds past a short plane, and what it reads after a misplaced record header, is not established; the editor writes cells into the records. Only a map from another tool or a damaged one meets this | A run of the original on such a map | OPEN |
