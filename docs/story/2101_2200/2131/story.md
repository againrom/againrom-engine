# Selected heroes share the nearby sacks

## Result

Press P to send several heroes for sacks at once. They split the work and look again after each pickup.
Give one hero another order and the others keep collecting. A click still sends one hero for one sack.
If a sack disappears, a lone collector reaches its cell before looking again. A group can turn sooner.

## Authority

- Owner: make this the usual action of P in both games, with or without mods.
- DIV-6571 gives the first game the collect key. DIV-7928 extends the key to the selected heroes.
- R2-ENGINE-3605 describes the second game's sender. R2-ENGINE-3745 gives the next group pass.
- AI-645 gives the search from the empty cell.

## Rules

1. A lone hero takes the first reachable sack in the usual ring order. A sack underfoot comes first.
2. Heroes searching together share distinct sacks in sight, favouring more collectors and then less walking.
3. A crowd can delay collection. The hero searches again on a group pass and stops if no sack is reachable.
4. An order for one hero replaces that hero's collection. A click orders one pickup. Gold enters the owner's purse.
5. After a loss, a lone collector first reaches the empty cell. Groups turn at once. Loading resumes collection.
6. Only the initial orders travel over the network. All peers choose the next sacks from the same world.

## Code

| kind | its one builder | change |
|---|---|---|
| key press | `mapWorld.grab` | sends selected members to `World.CollectOrders` |
| walking cost | `World.floodCosts` | shares the route heap and occupancy plane with the forward search |
| search budget | `collectSearch.orders` | shares 6,000 settled cells across owners per press or step |
| assignment | `matchCollect` | matches the cheapest candidates per owner in entity order |
| pickup | `World.stepSackPickup` | records heroes due to search together after the unit walk |
| order | `World.applyCommands` | applies the next pickups before the step closes |
| mission save | `World.Actions` | keeps each pending order in its existing actor record |

Each search reserves its whole clipped window and returns unused cells. A window larger than the budget
takes the pass alone. It finds connected row runs with the same movement test and picks in ring order.
The first owner and hero rotate with the world clock through the entity list on group passes.

On a fixed map every pass with waiting heroes can finish at least one search. A deferred hero keeps
`PendingCollect`. On a stable roster each waiting hero gets first choice within one rotation.
A full search without a free reachable sack ends the order. A refused take ends it too.

After eight failed near searches with a fellow hero nearby, the next group pass can assign a detour.
The same cost search supplies its first step and route. The saved target and stall count survive the wait,
including passes without budget. A step clears the count. Sixteen failures without a step end the walk.
This bounds retries even when the planner sees a path the walker cannot use. A lone hero walks as before.

## Proof

| test | rules |
|---|---|
| `TestCollectChoosesTheClaimsLastCellOfTheFirstSuccessfulStep` | 1 |
| `TestCollectGivesTheSackToTheHeroStandingOnIt` | 1, 2 |
| `TestCollectMatchingAgainstExhaustiveAssignments` | 2 |
| `TestCollectAssignsByRouteAndReservesPendingPickups` | 2 |
| `TestCollectBoundsEachSearch` | 1, 2, 3 |
| `TestCollectSkipsDetoursAndSealedSacks` | 2, 3 |
| `TestCollectStopsAtAnyNewOrder` | 4 |
| `TestCollectPartyDrainsDenseField` | 2, 3, 4, 5 |
| `TestCollectChangesCourseWhenASackVanishes` | 5 |
| `TestSecondGameCollectKeySharesWorkAndIgnoresSelectionOrder` | 2, 5 |
| `TestReleaseFirstGamePartyContinuesAfterSAVLoad` | 5 |
| `TestPartyLootPeersCollectOnce` | 6 |

Release tests at the release: `TestReleaseCollectKeyRetrievesDroppedGold`,
`TestReleaseFirstGamePartyContinuesAfterSAVLoad`.

## Open debt

none
