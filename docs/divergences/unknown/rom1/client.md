# Divergences: client

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7771 | mission tip / first picture after a town | - | `MENU-525` saw no tip on the first picture of mission 30 in one English run. The amended `SESS-308` keeps the previous tip through town until the opening dialogue ends. `SESS-259` found no direct removal on mission end | The mission view restores an open tip through town until closed or replaced | UNKNOWN | The first picture and the inferred lifetime differ | Check visibility and lifetime separately at the gate and before the opening dialogue ends on mission 30 | OPEN |
