# A struck computer unit looks at its attacker's cell, and the second game's area defence and patrol follow the original

## Result

A computer unit that stands alone and is struck from outside its sight now sees the units on the cell the blow came
from for twenty-one scans, and strikes the one in reach. It does not walk to the cell. In the second game an area
defence order resets each member's command fields and holds it at its own cell, and selecting a patrol starts its
tick count at zero. A caster inside its own Darkness remembers its own cell. The first blow update, the evacuation
route and the patrol's step count stay as before, each named in the divergence ledger.

## Authority

- Owner: «еще пачка правок исследований и реализации».
- Claims AI-983 and AI-984 (first game); R2-ENGINE-2190, 2191, 2192 and 2194 (second game).
- DIV-5562 (first blow update), DIV-5563 (patrol step count), DIV-5403 (evacuation), DIV-5404 (area defence).

## Rules

1. A standing computer unit's target scan adds the units on its remembered attacker cell, then keeps those in reach.
2. Each such scan ages the remembered cell, and the cell is dropped after twenty-one scans.
3. An attacker that has left the remembered cell is not found through it; a human owner's unit takes no stamp.
4. A caster inside its own Darkness remembers its own cell and gains no candidate from it.
5. In the second game area defence and Guard reset each member's command fields and hold it at its own cell.
6. In the second game selecting the patrol sets its point to the first member's cell and its counter to zero.

## Code

| kind | its one builder | change |
|---|---|---|
| standing target scan | `actorCandidates` in `pkg/sim/escort.go` | reads the sight stamp with the attack notices |
| remembered-cell stamp and hit hook | `stampAttackNotices`, `flipOnBlow` | unchanged: the hook already writes at once |
| group order runner | `standScriptedMembers` in `pkg/sim/standground.go` | a hold row as data: Stand Ground or Dwell |
| group order runner, patrol | `setGroupWords` rows | a select row that zeroes the counter, by profile data |
| attack charge phase, evacuation init | `advanceAttack`, none | unchanged: see the two divergence rows |

## Proof

| test | rules |
|---|---|
| `TestStandingScanAddsTheRememberedAttackerCell` | 1, 2 |
| `TestStandingScanFollowsTheStoredCellAndTheOwnerCondition` | 3 |
| `TestStandingScanKeepsTheReachLimit` | 1 |
| `TestACasterInsideItsOwnDarknessRemembersItsOwnCell` | 4 |
| `TestAreaDefenceResetsEachMembersCommandFields` | 5 |
| `TestSelectingTheRoamProgrammeZeroesTheSecondGamesCounter` | 6 |

Release tests at the release: none.

## Open debt

- The first blow update and the first game's zero charge: DIV-5562 waits for an owner decision to re-baseline.
- The patrol's drawn step count rests on an unread divisor: DIV-5563. The evacuation trigger: DIV-5403.
