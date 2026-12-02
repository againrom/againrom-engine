# Group moves and orders answered as in both originals

## Result

A petrified unit now stays in its group's order and walks when it is freed. A group sent to the edge of the map
gets places inside the playable area, and a group forms around where a unit between two tiles really stands. An
order at a target that is gone leaves its units in one group, walking on to their place, and an order whose first
unit is gone is dropped. A unit that turns before a step keeps its next tile, and a flying unit waits only for
walking units.

## Authority

- Owner: both games behave as the original.
- AI-521, AI-1017, AI-1018, AI-1019, MOVE-216, MOVE-217, MOVE-218, MOVE-219, MOVE-220 for the first game.
- R2-ENGINE-2310 to R2-ENGINE-2318 for the second game.
- DIV-5126, DIV-5127, DIV-574 amended; DIV-5633 and DIV-5634 are new.

## Rules

1. When a group order lists a petrified unit, it counts in the centre, takes its place and stands until freed.
2. When a member's place is past an edge, each axis is one byte, clamped to 8 up to the map's size less 9.
3. When a listed unit is between two tiles, the formation centre reads its own point, not its tile's middle.
4. When an order's target is gone, its units join one new group of order 0, walk on to their own cell and start nothing.
5. When an order's first unit is absent, in the dead state or another player's, the order ends; others are skipped.
6. When a destination is unreachable, the player sees nothing, as in the original without its trace switch.
7. When a walker must turn, it holds its next tile from the call that chose it, through a save, until it changes.
8. When a flyer is blocked, it waits for a moving ground unit in the tile and never for another flyer.
9. When a group's commanded cell or a patrol's tail is in the border, it stays the ordered cell.
10. When a fallen unit (health 0 to -9) is listed, it alone is skipped, in any place but a Retreat's first.
11. When two presses name one target in one tick and share a unit, they are two orders.

## Code

| kind | its one builder | change |
|---|---|---|
| group order dispatch | `pkg/sim/ordermembers.go` `orderMembers` | one resolver for group, retreat and target orders |
| formation place | `pkg/sim/group.go` `Bounds.clamp` | one byte per axis, playable cells; the map for the rest |
| formation centre | `pkg/sim/group.go` `groupCentroid` | reads `savedProjectileTargetPoint` |
| attack order entry | `pkg/sim/ordermembers.go` `resolveTargetOrder` | target looked up after the units |
| step start and tile claim | `pkg/sim/route.go` `routeScratch` | `stepClaimOf` derived from the saved walk |
| wait verdict | `pkg/sim/walkrefresh.go` `blockedVerdict` | ground layer, own claim |
| mover bytes | `pkg/sim/currentmotion.go` `ProjectActorMotion` | a turning walker's claim |
| pending orders | `pkg/game/pendingcommands.go`, `queueGroup` | a listed order reaches the World with its press's tag |

## Proof

| test | rules |
|---|---|
| `TestAPetrifiedMemberTakesTheGroupMove` | 1 |
| `TestAFormationPlacePastTheEdge`, `TestAGroupDestinationIsClampedIntoTheMap`, `TestTheCommandedCellIsNotClamped` | 2, 9 |
| `TestTheFormationCentreReadsAMemberBetweenTiles` | 3 |
| `TestAnOrderWhoseTargetIsGoneRegroupsItsUnits`, `TestAnOrderAtAGoneTargetLeavesTheWalk`, `TestAnOrderAfterAGoneTarget`, `TestAGoneTargetLeavesTheOrderInForce`, `TestTheClientOrderAtAGoneTargetLeavesTheWalk` | 4 |
| `TestAnUnlistedFirstMemberEndsTheOrder`, `TestAnAbsentOrFelledMemberIsSkippedAndTheRestAreOrdered`, `TestTheClientPressSkipsAFallenFirstUnit` | 5, 10 |
| `TestTwoPressesAtOneTarget`, `TestEachPressAtATargetHasItsOwnTag` | 11 |
| `TestARefusedDestinationSaysNothing` | 6 |
| `TestAWalkerClaimsItsNextTileBeforeItsTurn`, `TestALoadedTurnHoldsItsClaimedTile`, `TestAnOftenLoadedCrowdWalksTheSame`, `TestASaveInTheTurnLoadsTheSameWalk` | 7 |
| `TestAFlyerWaitsForGroundUnitsAlone` | 8 |

Release tests at the release: the saved-game and movement release tests of both games; none is new.

## Open debt

- DIV-5633: the second game's order list, scroll return and group programme.
- DIV-5634: the trace switch and its notice.
- DIV-5127: the second game's refused store on a cell another unit holds.
- The client queue names no player, so the ownership half of rule 5 is reached by retreat and by named players.
- A fallen unit is in the originals' list and takes the order; here it is skipped, as before. Retreat keeps
  DIV-574: a fallen or off-map first unit ends it.
- Two presses of one kind and target in one tick that name different units share one tag, as group orders do.
- Unknown: whether the originals list an off-map first unit; here it is listed.
- Unknown: a SAVE made in the turn of a casting or petrified unit, and a teleport or a boarding in the turn.
- Unknown: the original's cell where a place at the border is closed to the unit.
- Unknown: which shipped scripts send order 2, 4, 5 or a patrol to a cell in the border.
- Unknown: what a unit at a scroll's approach does after its scroll is returned; here it walks to that cell.
