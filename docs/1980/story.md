# A computer unit that can teleport away fights what is in range instead of idling

## Result

In the second game a computer unit that is hurt below its flee threshold and can cast Teleport no longer ignores a
hostile that is only six to ten cells off. The flee test sees that hostile, but the Teleport check looks five cells
out and finds none, so the unit now takes the idle planner: it turns on the nearest visible living hostile within its
attack range plus one cell and strikes without taking a step, or stays where it is when none is in range.

## Authority

- R2-ENGINE-3001 (High / Medium): a Teleport-ready unit whose hostiles stand 6 to 10 cells away takes the idle planner;
  it attacks a hostile already in range or stays.
- R2-ENGINE-1788 (High): the idle planner picks the nearest candidate within the cast or weapon range plus one; found,
  it stores an attack on it; none, a mage tests its self-Heal; no body on this path walks.
- DIV-5016, DIV-5017: said the idle planner was not modelled. Epic 134 questions 10 and 77 (one rule).

## Rules

1. A Teleport-ready unit past the flee test with no living hostile within five cells casts nothing and walks nowhere.
2. It takes an in-place attack order on the nearest living visible hostile within its attack range plus one cell.
3. When no such hostile exists it plans nothing and its automatic Heal runs as before.

## Code

| kind | its one builder | change |
|---|---|---|
| hostile sight list | `pkg/sim/reacquire.go` nearestHostilesWithin | the reacquisition's list builder split out and shared |
| target pick | `pkg/sim/engage.go` chooseTarget, orderAcquire | used as they are |
| flee by Teleport | `pkg/sim/withdraw.go` teleportEscape | calls the idle planner when no living hostile is listed |

## Proof

| test | rules |
|---|---|
| `TestIdlePlannerAttacksTheNearestHostileInRangeWithoutMoving` | 1, 2 |
| `TestIdlePlannerStaysWhenEveryHostileIsBeyondItsRange` | 1, 3 |

## Open debt

- Q4 (evacuation walker): not built. R2-ENGINE-4512, 4514, 4515 found no unit holding
  order 0x18 or 0x19 in saves or runs, and no setter is reached (R2-ENGINE-2194). DIV-5403 keeps it.
- Q68 and Q114 were already built: the Diplomacy Settings window writes the relation bits (DIV-6299) and Alt+T posts
  the trigger trace line (DIV-2775). Dropped.
- The first game, the back-off and non-teleporting units are unchanged. The planner's byte 0xb is not modelled.
