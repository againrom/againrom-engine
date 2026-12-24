# Divergences: simulation

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7311 | map script / two structures of one map with the same number | - | `TRIG-309` (High for the rule): the script uses the last unit, player, group or structure entered under a number. Which of two structures is the last was not read | `ScriptStructures` (`pkg/mapload/script.go`) keeps the first record of the map; units, groups and players keep the last one | UNKNOWN | A count over the 217 maps of both games (75 first-game, 142 second-game, EN, RU and the demo) finds no repeated number of a unit or a structure, so it shows only on a map of one's own | Research reads the order of the list of structures | OPEN |
