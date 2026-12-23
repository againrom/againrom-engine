# Divergences: combat

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2894 | AI / a Group Move order with no destination | Owner: one kind of World from mission start (story `1395`) | `AI-1473` (High / Medium / Unknown): the group Move arm does not test whether the member's cell was written. The constructor zero is taken as cell (0, 0) and the walk goes there, or to the substitute cell the search picks. Whether play reaches this is Unknown | A member whose order destination is (0, 0) acquires where it stands instead of walking to cell (0, 0) | FIDELITY-DEBT | The arm is read and differs. No play is known to reach it: it needs a unit that joins a computer Group after the script sent it (Medium). Not built: no known play reaches it, and a build order without a destination of its own would send a unit to the map's corner. The run `AI-1473` names decides it | The member walks to cell (0, 0) or its substitute, as the arm does, unless the run `AI-1473` names shows that no play reaches it | OPEN |
