# Divergences: simulation

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6829 | sim / script checks 6 and 15 on a fallen body before its teardown | - | `TRIG-CHECKGEOM-130` (High): check 6 stores 255 only when a unit's `+0x54` is 0x10, else the distance. `TRIG-NEAREST-029` (High for the arm): check 15 takes every member of the player's groups with no liveness test. `TRIG-REAP-017` (High): that state and the leaving of the group come at the teardown. `HERO-ZERO-070`, `HERO-DECAY-069` (High): a ground body at health 0 waits without end, one at -1 to -9 up to 36 full ticks | `scriptDead` answers both checks: once a body's dying time has run out it reads 255 to check 6 and is left out of check 15, though its teardown has not come. Checks 1, 5, 8 and 18 use the teardown (`scriptCountRules`) | FIDELITY-DEBT | A fallen body whose dying time has run out is dropped too early: a body at health 0 waits without end in the original and is still near | Checks 6 and 15 on the teardown rule that checks 1, 5, 8 and 18 use (`scriptListed`) | OPEN |
