# A network map runs on while a hero is in a Shop or an Inn

## Result

While one player trades in a shop or sits in an inn of a network map, the map goes on for everybody.
A message of the map no longer stops both players behind the page: it waits until the page closes.
When the mission is decided, the page closes and the result shows.
On a map played alone, gold and things that arrive while the page is open are no longer lost when it closes.

## Authority

- `R2-ENGINE-5011` (High for the gate), `R2-ENGINE-3733`: a page leaves the session tick running.
- `R2-ENGINE-1912`: the hero inside is off the map until he leaves.
- `SESS-SCREEN-003`, `TOWN-373`: the same gate in the first game.
- Owner, MP-8: the shop and the inn are among the buildings of a session map.
- DIV-5308 (closed here), DIV-4219, DIV-5294, DIV-6710: the page, the map under it, the leave, the waiting message.

## Rules

1. When a Shop or Inn page is open on a session map, the map runs on under it on every engine.
2. When the hero in the page buys, the deal is a command of the turn and both worlds stay equal.
3. When the world changes the purse or a pack, the open page shows it and the next deal counts from it.
4. When a mission message is raised under the page, it waits and the map does not stop.
5. When the mission is decided under the page, the page closes as its exit does and the result shows.
6. When the page closes, the hero returns to the map in both worlds.

## Code

| kind | its one builder | change |
|---|---|---|
| room page of a mission | `OpenMissionShop` in `pkg/game/missionshop.go` | `refreshPlayerPages` serves every session map |
| mission notice | `settleNotices` in `pkg/game/secondgamenotices.go` | waits under a page; an outcome closes the page |
| close of the pages over a map | `closeMapPages` in `pkg/ui/gamemenucontext.go` | one more caller, no change |

## Proof

| test | rules |
|---|---|
| `TestNetworkMapRunsOnWhileAHeroTradesInAShop` | 1, 2, 6 |
| `TestSessionPageFollowsTheRunningWorldAndClosesForTheOutcome` | 1, 3, 4, 5 |
| `TestASessionMapRunsOnUnderTheShopPage` | 1 |

Release tests at the release: none.

## Open debt

- The goods of a Shop are each engine's own; they are not part of the world both engines share.
- A dialogue, a menu or the pause on the map itself still holds both worlds.
