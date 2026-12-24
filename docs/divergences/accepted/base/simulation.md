# Divergences: simulation

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7266 | second game SAV / an effect laid in a step whose first run is still ahead | Every SAVE writes the current state; where the second game's form is not read, its SAVE keeps the first game's record | `MAGIC-938`, `MAGIC-939`, `R2-ENGINE-6250`, `R2-ENGINE-6251`: an effect laid in a step enters the world's list and first runs in the effect part of the next step, before any unit. `SAV-1989`: the first game's SAVE writes it as a PointEffect or an AreaEffect that has not run. The second game's record of such an effect is not read | Both games: every source lays through one route (`layPoint`, `layArea`), and the effect runs in the next step's effect part. Both games write the first game's record of an effect that waits, and a LOAD reads it back; a SAVE of an older build holds none | FIDELITY-DEBT | An original second game that opens a SAVE made in the one step between a cast and its effect reads a record whose form is assumed | The second game's record of an effect that has not run is read, and its SAVE writes that | OPEN |
