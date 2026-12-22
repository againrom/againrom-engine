# The script witness proves every reported campaign script rule

## Result

The game plays as before. The full campaign script witness now refuses an extra reachable
operation and checks each drop cell, each check silence and each trigger decision against
the exact expected value. Presence, effect-time and group script actions now also prove
the state they must leave untouched. A broken rule in any of those places now fails the
witness before release.

## Authority

- Owner: «Запускай 8 историй по расхождениям друг за другом»
- DIV-387: one repeated witness-fidelity class over seven weaker oracle buckets.
- Claims TRIG-CLOSURE-037, TRIG-DROP-013, TRIG-COND-003, TRIG-OFFMAP-041,
  TRIG-RETURN-042, TRIG-MAPGROUP-043, TRIG-EFFECTTIME-034, TRIG-CELLEFFECT-045,
  AI-SCRIPTATTACK-120, AI-DEFEND-111, AI-FOLLOWSET-116, TRIG-GRPARM-047 and
  TRIG-GRPLIMIT-048 own the exact rules.

## Rules

1. An extra reachable operation outside the 52 claim-backed rows fails the full check.
2. Each shipped drop node reports its exact DropCells cell and byte coordinates.
3. Each shipped check reports exact silence or write state and exactly one of the two.
4. Each trigger reports its compared pair values, short-circuit, decision and latch.
5. Presence 16, 17, 18, 32 and 33 change only their named state; failed placements change nothing.
6. Effect-time 29 and 30 update every matching effect, including duplicates, and no nonmatch.
7. Group 10, 11 and 15 set the acquire anchor, the defend and follow states and resets.

## Code

| kind | its one builder | change |
|---|---|---|
| script witness | `cmd/scriptcoverage/triggeroracles_test.go` | new table for the 52-key filter, drop cells, checks and triggers |
| simulation witness | `pkg/sim/triggeroracles_test.go` | new table for presence, effect-time and group state |

## Proof

| test | rules |
|---|---|
| `TestTriggerClosureRejectsExtraOperationAndDropCells` | 1, 2, 3, 4 |
| `TestTriggerGroupAndPresenceClosureMutations` | 5, 6, 7 |

Release tests at the release: none.

## Open debt

- none.
