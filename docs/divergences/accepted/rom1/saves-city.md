# Divergences: saves city

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1203 | first SAVE of a mission / equality with the original's own first SAVE | - | `SAV-1100` (Medium) and `SAV-1101` (High): the original loaded engine-built mission 10 documents and played on. `SAV-1813` (High / Medium / Unknown): the values a map-born actor has at its first SAVE, and seven bytes no constructor sets | Every shipped mission writes its first SAVE from the constructed World and continues from it after a cold LOAD | DEVIATION | Whether each field of that first SAVE equals the original's own is not compared for a mission later than 10 | Original EN: new campaign, enter mission 10, SAVE at once; the same in the engine; compare the records field by field. Then load the engine's file in the original, walk one minute, SAVE | OPEN |
