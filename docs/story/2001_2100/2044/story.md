# A new enemy chosen during a swing waits for the next blow

## Result

In the first game a unit that takes a new enemy during a swing finishes the blow on the old one.
It strikes the new one next, whether the player, a script or the computer chose it.
A save made in the middle of the swing keeps both enemies, also when the old one is a building.
A save of the original loads with the enemy each unit was really ordered to attack.

## Authority

- Owner direction: the epic that settles the divergence ledger; the engine is the original.
- `UNIT-625`, `SAV-1867`: the queued and the active victim, the copy at order progress 0, LOAD and SAVE.
- `AI-350`, `AI-354`, `AI-355`, `AI-365`: the executor, the strike, the attack setter, the failure tail.
- `TRIG-TARGETID-032`: script check 9 reads the order's victim. `AI-762`: a drawn cast leaves a strike alone.
- DIV-2352 closed; DIV-1608, DIV-1607, DIV-1564 and DIV-1725 narrowed; DIV-6842 to DIV-6844 new.

## Rules

1. When a first-game unit gets a new victim during a strike, also by a drawn spell, the strike ends on the old one.
2. When the strike is over, the unit strikes the new victim in reach; out of reach it walks or only turns to it.
3. When a refused walk makes a unit pick a victim, the pick is active at once and does not wait.
4. When an original save is loaded, the queued word is the order's victim and the active word the strike's.
5. When a loaded active word names no record, the unit has no active victim; a queued one keeps its number.
6. When a game is saved, both words come from the current state, and a loaded pair is written back equal.
7. The state hash holds the queued victim behind a strike and never the last one struck.
8. Two peers that take the same choice in the same swing stay equal.
9. The second game keeps its present behaviour.
10. While a unit is queued, a strike at a building stays one; walk, turn or idle is the queued order's own mark.
11. When script check 9 asks for a unit's victim during a strike, it gets the queued one.

## Code

| kind | its one builder | change |
|---|---|---|
| queued victim | `pkg/sim/pendingattack.go` | every writer of an order's victim queues; the queued order has its own mark |
| attack order | `pkg/sim/engage.go` `orderAttack` | one queue decision, from the game's profile row |
| armed cast | `pkg/sim/creaturecast.go` `armCastApproach` | its victim queues behind a strike |
| refused route | `pkg/sim/refusedroute.go` | its pick replaces the active victim at once |
| World carriers | `pkg/game/worldcarriers.go` | one row: the last struck victims |
| actor LOAD and SAVE | `pkg/game/savactoractions.go` | both words read by `savedVictimsOf`, written from the World |

## Proof

| test | rules |
|---|---|
| `TestAnyVictimChosenDuringAStrikeWaits` | 1, 2, 7, 8, 9, 10, 11 |
| `TestLoadAndSaveKeepBothVictimWords` | 4, 5, 6, 10 |
| `TestOnlyTheRetreatFailureTailKeepsThePhaseOnAPick` | 3 |
| `TestRetreatActiveFailureTailReinstallsProgressWithoutResettingPhase` | 3 |
| `TestPendingAttackCurrentSAVKeepsActiveAndRequestedVictims` | 1, 6 |
| `TestSaveAfterAnOrderKeepsNoLoadedActionLinks` | 6 |
| `TestAPlayersFighterWalksPastEnemiesAndStrikesOnArrival` | 1, 2 |

Release tests at the release: the save round-trip gate, the loaded-cycle, mid-strike and battle walks.

## Open debt

- DIV-1608: a queued structure, and a queued victim beside a movement or a cast.
- DIV-1607: a weapon caster that would hit its own side changes the active victim at once.
- DIV-6843: a loaded pending order 2 walks to a victim out of reach.
- DIV-6842: the second game's two words at LOAD and SAVE have no claim.
- Owner-accepted, no debt: DIV-6843.
