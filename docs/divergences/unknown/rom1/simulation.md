# Divergences: simulation

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7311 | map script / two structures of one map with the same number | - | `TRIG-309` (High for the rule): the script uses the last unit, player, group or structure entered under a number. `TRIG-315` (High for the order and the overwrite, Medium that nothing leaves the list in between): at the load of the map the structures are entered in the order of the records, so the last record of the file wins; the order after a LOAD is Unknown | `ScriptStructures` (`pkg/mapload/script.go`) keeps the last record of the map, as units, groups and players keep the last one, and does the same after a LOAD. The map editor names the same structure | UNKNOWN | The load of the map agrees. After a LOAD the engine reads the map again; the original reads the list its SAVE gave back. A count over the 217 maps of both games (75 first-game, 142 second-game, EN, RU and the demo) finds no repeated number of a unit or a structure, so it shows only on a map of one's own | Research reads the order of the restored list of structures | OPEN |
