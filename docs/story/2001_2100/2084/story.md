# What the original leaves out of a map is left out here too

## Result

A unit that a map puts on ground it cannot stand on, inside a building or on another unit no longer appears in
the mission, in both games. A unit of an unknown kind does not appear either, and on a map for several players
of the second game none appears in the top rows. A bad item in a sack is left out and the other items stay.
The map check names each of these cases to the author. No shipped campaign map holds one, so the campaigns
play as before.

## Authority

- Owner: a mechanic is common to both games until claims of both sides separate it.
- `AI-1542`, `UNIT-LOAD-159`, `R2-ENGINE-1325`, `R2-ENGINE-5465`: the rows the builder skips.
- `MOVE-394`, `R2-ENGINE-2094`: the placement tests the whole footprint against ground, structures and units.
- `TERR-PASS-051`, `TERR-MOVE-057`, `R2-ENGINE-809`, `R2-ASSET-327`: the object bit stops a Ghost and a Bee.
- `MOVE-120`, `MOVE-141`: an actor draws its facing at its construction, before the placement test.
- `R2-ENGINE-2651`, `R2-ENGINE-3048`: the second game places no unit above row 12 of a session map.
- `ALM-LINK-322`, `ITEM-LOAD-180`, `R2-ENGINE-1327`, `R2-ENGINE-1513`: the items the loader leaves out.
- `TRIG-263`, `R2-ENGINE-4292`: the once mark is stored only with a complete condition pair.

## Rules

1. When a footprint cell of a unit is closed to its movement domain, or an earlier unit of its layer holds it,
   the unit is not placed and takes no cell. A Ghost or a Bee crosses water and stops at a tree and at a
   building's closed cell. Walkers and ghosts share a layer; flyers have their own.
2. When no definition answers a unit's class, it is not placed (DIV-7122). A first-game person whose row is not
   found is kept, because his row is composed at the start.
3. When a map of the second game is made for more than one player, a unit above row 12 is not placed.
4. When a unit is left out, the ones that stay take consecutive ids. A unit left out for its place or its class
   has drawn its facing; one with an unknown owner has not.
5. When an item has class 0 or 15, or links a type-9 record that has a cell, it is left out. The gold and the
   other items of its record stay.
6. When no condition pair of a trigger has two nonzero ids, its once mark is lost and it runs on every pass. The
   second game also asks that both ids name a condition.
7. When the map check meets a case of rules 1 to 3, 5 or 6, it warns, in the language of the install.
8. When a companion of the party has a placement that is left out, he still takes its unit number.
9. When a plain map is opened from the map list, it holds the units a mission on it would hold.

## Code

| kind | its one builder | change |
|---|---|---|
| unit withdrawal | `PlacementFates` in `pkg/mapload/borderplacement.go` | ground, footprint, taken cell, class, row 12 |
| start draws | `withdrawnBefore` in `pkg/mapload/borderplacement.go` | every unit left out after construction |
| map loot | `lootItems` in `pkg/mapload/fromalm.go` | sacks and unit goods pass over a left-out item |
| script compiler | `compileScriptFrom` in `pkg/mapload/script.go` | once mark by the profile's pair rule |
| map check | `mapRules` in `pkg/game/mapcheck.go` | rule `left-out`; `unit-terrain` reads the fates |

## Proof

| test | rules |
|---|---|
| `TestAMissionStartLeavesOutWhatTheOriginalLeavesOut` | 1, 2, 3, 4, 5 |
| `TestMapCheckNamesWhatTheGameLeavesOut` | 1, 2, 5, 6, 7 |
| `TestCompileRoutesApplyProfileEmptyRule` | 6 |
| `TestStartMissionFromWithdrawsAPartyCompanionTheMapPlaces` | 8 |
| `TestOnlyTheGameFrontEndBuildsAWorld` | 9 |

Release tests at the release: none of its own; no campaign pin is expected to move.

## Open debt

- DIV-7121: the claims disagree on a unit on the border ring. It stays left out, as before.
- DIV-7122: no claim says whether a unit of an unknown kind stands in the mission.
- A file with heights and no tiles is still refused: no claim says what the game shows after it opens one.
