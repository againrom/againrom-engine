# A chase survives a save and a load

## Result

A unit chasing an enemy when the game is saved keeps chasing it the same way after the save is loaded. A save the
original game made brings its chases along too: the chasing unit continues its planned way instead of planning it
afresh. A save this game writes holds each chase where the original keeps it, so the original reads it as well.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 5.
- `SAV-1465`: the seven pursuit fields are mover bytes saved raw; LOAD maps a nonzero victim key only on an
  identity-map hit and only at actor stage zero (`SAV-1406`, `SAV-HUMRESUME-460`).
- `AI-413`, `AI-415`, `AI-417`, `MAGIC-538`: what each field holds; the search writes the walk claim's words.
- DIV-2562 narrowed to the route list an original LOAD hands the search; DIV-5386 amended, the second game unchanged.

## Rules

1. SAVE writes the victim key, static count, aim, route end and both pass counts of every first-game search.
2. LOAD adopts a search whose key names an actor in the identity map, for an actor at stage zero.
3. A key the map lacks, or an actor at a nonzero stage, adopts no search and the mover keeps the key.
4. The first order at the victim of an adopted search keeps the search and its route.
5. A pursuit saved and loaded continues to the same next steps as the uninterrupted world.
6. The first game's action supplement no longer carries the search; the second game's still does.
7. After an original LOAD, a chase saved and loaded keeps its search, ordered or still on the original's motion.

## Code

| kind | its one builder | change |
|---|---|---|
| SAV mover-bytes writer | `pkg/game/worldsavemotion.go` projectMotion | calls `World.ProjectPursuit` on every live mover it writes, projected or old bytes; `savmotion.go` projectSavedActorMotions does the same for a current motion |
| pursuit fields in a mover | `pkg/sim/moverbytes.go` putMoverPursuit, moverPursuitOf | through the mover body table |
| SAV mover-bytes reader | `pkg/game/savmotion.go` importSavedActorMotions | key, stage gate and identity map to `ImportOriginalPursuits` |
| pursuit state | `pkg/sim/pursuitsearch.go` pursue | aim and route end shared with the walk claim |
| action supplement | `pkg/sim/actioncontinuation.go` Actions, restoreActions | search only where no mover; absent keeps the mover's |
| attack setter | `pkg/sim/engage.go` attachAttack | keeps an adopted search for its victim |

## Proof

| test | rules |
|---|---|
| `TestCurrentSAVCarriesThePursuitSearchInTheMover` | 1, 5, 6 |
| `TestLoadMapsThePursuitKeyOnAHitAndKeepsItOnAMiss` | 2, 3 |
| `TestLoadLeavesThePursuitKeyOfANonzeroStage` | 3 |
| `TestLoadAdoptsTheSearchTheIdentityMapNames` | 2, 3, 4 |
| `TestThePursuitSearchTravelsInTheMoverBytes` | 1, 3, 6 |
| `TestTheFirstOrderAfterALoadKeepsTheAdoptedSearch` | 4 |
| `TestSearchSurvivesSAVEAndLOADOfImportedMotion` | 7 |

Release tests at the release: `TestReleaseOgreTouchingHeroLoadsChargesAndResumesSAV`,
`TestReleaseOriginalMoverRouteRestoresOnLoad1134`, `TestReleaseMilestone2CurrentProducers1162`,
`TestReleaseIdleAIMoverCacheColdLoad`, EN and RU.

## Open debt

- DIV-2562: after an original LOAD the search counts the route the walk continuation chose, dynamic list first.
