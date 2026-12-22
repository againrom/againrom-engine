# A second-game hero leaving a Shop or an Inn on a multiplayer map stands where the original puts him

## Result

In the second game, a hero who leaves a Shop or an Inn on a multiplayer map now stands where the original puts him.
He stands on his own entry cell when it is free. Otherwise a few nearby cells are tried in the original's random order
and then the small square around him in the original's scan order. A cell near the map's top edge is never chosen.
The first game's multiplayer Shop and the second game's campaign Inn are unchanged.

## Authority

- Owner: «Мультиплеерная составляющая для прохождения одним игроком».
- `R2-ENGINE-2636`: a leave on a hosted map tries the entry cell twice, six random cells, then the 3 x 3 square x outer.
- `R2-ENGINE-531`, `R2-ENGINE-2094`: y is drawn before x, the cell is clamped to [8, W-9] by [8, H-9], a row below 12
  is skipped (clamped in the random tries, unclamped in the square).
- `R2-ENGINE-790`: rand(r) returns 0..r.
- DIV-5294 (changed, moved to a new area file): the leave search is built; the no-pass outcome is Medium and the
  engine's nearest free cell stands in. DIV-2618 now states the Summon row skip. DIV-5308 points to DIV-5294.

## Rules

1. When a second-game hero leaves a Shop or an Inn on a session map and his entry cell is free, he stands on it.
2. When that cell is taken, he stands on the first free of six random cells, each drawing y and then x over -1..+2.
3. When every random cell is taken, he stands on the first free cell of the 3 x 3 square scanned x outer, y inner.
4. When a candidate's row is below 12, it is skipped; a random cell is first clamped into the map's 8-cell band.
5. When a first-game session Shop or a second-game campaign Inn is left, the hero stands as before.
6. When no candidate passes, he stands on the free cell nearest the entry cell, else stays off the map, as before.
7. When a Summon or an Outpost member is placed, a row below 12 is skipped on a session map and on no other.

## Code

| kind | its one builder | change |
|---|---|---|
| placement search | `World.placementCell` in `pkg/sim/presence.go` | row data `placeSearch`; the row bound reads the session map |
| its callers | `World.position` (leave, return, instant 18), `secondPlacement` (Summon, Outposts via `outpostPlacement`) | unchanged search; Summon and Outposts now skip row 12 on a session map |
| free-cell test | `World.placeAt` over `placementOpen` | unchanged; every candidate goes through it |
| Shop and Inn leave | `World.leaveBuilding` in `pkg/sim/buildingvisit.go` | a session map runs the game's leave row |
| per-game row | `gameProfile.sessionLeave` (`secondGameSearch`) in `pkg/sim/gameprofile.go` | second game: y first, band 8, row 12; first game: zero |
| hero placement | `World.placeAt` | unchanged |

The random draws come from the world's one stream, `rng.uniform(r)`, over 0..r as rand(r). A seeded stream draws at
r = 0 too, so a leave's two radius-0 tries consume four values; the original-mode stream draws nothing at r = 0. The
death return on Space keeps the nearest free cell search: it never called the leave search, so it is unchanged.

## Proof

| test | rules |
|---|---|
| `TestSessionLeaveStandsOnItsFreeEntryCell` | 1 |
| `TestSessionLeaveDrawsYThenXUnderAFixedSeed` | 2 |
| `TestSessionLeaveScansXMajorWhenEveryRandomCellIsTaken` | 3 |
| `TestSessionLeaveClampsAndSkipsRowsBelowTwelve` | 4 |
| `TestFirstGameAndCampaignLeavesKeepTheReturnSearch`, `TestLeaveStandsOnAFreeCellWithinThreeWhenItsCellIsTaken` | 5 |
| `TestSessionLeaveWithNoPassingCellStandsOnTheNearestFreeCell` | 6 |
| `TestSecondPlacementSkipsRowsBelowTwelveOnASessionMapOnly` | 7 |
| `TestSessionLeaveFromInsideTheBandStartsRadiusThreeOnTheClampedCell` | 4 |

Release tests at the release: `TestReleaseMultiplayerRouteSecondGame`, `TestReleaseMultiplayerRouteFirstGame`,
`TestReleaseStructureUse1150`.

## Open debt

- DIV-5294: when no leave cell passes the original leaves the hero out of the registry with bit 8 set (Medium); the
  engine stands the hero on the nearest free cell. Whether the hero moves during the visit is Unknown.
- R2-ENGINE-2636 is read in EN only; the RU leave is assumed equal.
