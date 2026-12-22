# The order machine builds each targeting, heal, patrol and guard kind once

## Result

Nothing a player sees changes in either game. Which enemy a unit strikes, whom a caster heals, how a patrol walks its
two points and how a guard holds its post are now each decided by one builder fed with rows and data, not by copies
that could drift apart. Every world hash, replay, golden and saved-game byte stays as it was.

## Authority

- Owner: one order, group and AI machine per game through one builder per kind; a second needs an owner decision.
- Owner: one story folding the kinds built twice: targeting rankers first, then heal pickers, then patrol and guard.
- DIV-5413 to DIV-5416 reserved and unused; no difference from the original was found.

## Rules

1. A unit's pick among enemies follows the ranking its order names; each ranking is a row, not a branch.
2. Every list of possible enemies admits a unit the same way: on the map, ordinarily targetable and hostile.
3. A guard decides once whether to hold, engage, walk home or look about; the actor arm and the loaded order apply it.
4. A patrol keeps one ring of nodes, authored or loaded, and moves on only when the actor stands on its node.
5. The command that arms a patrol writes ring, post, cursor and latch through the one writer of a patrol order.

## Code

| kind | its one builder | change |
|---|---|---|
| target ranking | `pkg/sim/targetchoice.go` chooseTarget | six rankings are rows; the loop holds no ranking branch |
| enemy admission | `pkg/sim/targetchoice.go` standingFoe | seven enemy lists call it once each |
| heal and support pick | `pkg/sim/autocastsetting.go` supportCast | unchanged; escort heal is not a pick |
| guard decision | `pkg/sim/guardarm.go` guardDecide | armGuard and savedGuard apply its verdict |
| patrol ring | `pkg/sim/nativepatrol.go` patrolRing | arm, loaded continuation and empty-route tail read it |
| patrol order fields | `pkg/sim/nativepatrol.go` patrolOrderFields | the patrol command writes through it |

Not folded: the callers joinEngagedGroup, coverEngage, commandPatrol; the predicate nativePatrol; escortHeal.

## Proof

| test | rules |
|---|---|
| `TestTargetRankingsLeadWithTheirOwnKey` | 1 |
| `TestOrderTargetSelectionHasOneBuilder` | 1 |
| `TestFoePopulationsAdmitThroughStandingFoe` | 2 |
| `TestGuardAndPatrolAreDecidedOnce` | 3, 4 |
| `TestPatrolEmptyRouteMovesOnOnlyNearItsPoint` | 4 |
| `TestLoadedPatrolCursorMovesOnAtItsNode` | 4 |
| `TestPatrolArmingWritesRingPostCursorAndLatch` | 5 |
| `TestThePostBlockEngagesNoDyingBody` | 3 |

The whole pkg/sim package passes without an edit to any test. Release tests at the release: none.

## Open debt

- Two owner questions: one healing mana floor for escortHeal and globalHealAllowed; one builder for the seven foe lists.
