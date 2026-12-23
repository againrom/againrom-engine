# A hero and a catapult notice an invisible enemy beside them

## Result

In both games a hero, any other person and a hired catapult now notice an invisible enemy on the next cell.
Two cells away he stays hidden from them, as in the original, and the body of a fallen one notices nobody.
In the second game a unit that a mission's script or an inn's escort task gave to a player is now remembered as given.
Both facts are kept when the game is saved and loaded, and a save of the original keeps its own values.

## Authority

- `R2-ENGINE-777`, `R2-ENGINE-1795` (High / Medium): the constructor stores detector 1, and a -1 cell leaves it.
- `R2-ENGINE-5221` (High / Medium): the same byte in a campaign's first mission save.
- `R2-ENGINE-1745`, `R2-ENGINE-4530` (High / Medium): the hand-over of actions 19 and 22 and of the Inn marks the unit.
- `R2-ENGINE-3750`, `R2-ENGINE-5223` (High / Medium): the mark is the middle byte of the saved word; LOAD restores it.
- `AI-449`, `AI-1381`, `AI-1534` (High / Medium): the first game's constructor stores 1 too (DIV-7011, closed).
- `PARTY-JOIN-025` (High): the first game's hand-over, read end to end, stores no mark.

## Rules

1. When a row states no detector, or the actor is a person, his detector is 1, in both games.
2. When an invisible enemy stands on the next cell, a hero and a hired catapult see him; two cells away they do not.
3. When a mission is saved, each actor's record holds the detector he has; a load gives him the record's.
4. When a save of ours from before holds 0 for such an actor, the load gives him 1.
5. When a hand-over gives a unit to a player in the second game, the unit is marked; in the first game it is not.
6. When a marked unit is saved, the middle byte of its word is 1; a load marks it again, and no save clears the byte.
7. When a unit of the player is dead or off the map, he shows no invisible enemy to the player, in both games.
8. When an original's mission of the second game is loaded and saved, both bytes of every actor stay as they were.

## Code

| kind | its one builder | change |
|---|---|---|
| actor definition | `pkg/mapload/spawn.go` Table.detector | the row's detector or the constructor's, asked by every arm |
| detector of the constructor | `pkg/mapload/spawn.go` ConstructorDetector | one constant, 1, for both games |
| sight query of a player | `pkg/sim/sight.go` groupDetects | counts living actors on the map only |
| hand-over | `pkg/sim/script.go` handOver | marks the unit where the game's profile says so |
| actor mark in the World form | `pkg/sim/binary.go` appendEntityMarks | the reward mark's codec, now of both marks |
| packed word of a record | `pkg/game/savform.go` secondActorTemplateKey | the middle byte from the mark |
| command block of a record | `pkg/game/savform.go` CommandKeep.Detector | written for a person too |
| actor LOAD | `pkg/game/originalactorregistry.go` | reads the mark, and a person's detector |

## Proof

| test | rules |
|---|---|
| `TestSecondHeroAndCatapultSeeAnInvisibleEnemyBesideThem` | 1, 2, 7 |
| `TestCampaignNewGameWorldIsUnchanged` | 1 |
| `TestSecondDetectorAndHandOverMarkCrossSaveAndLoad` | 1, 3, 4, 6 |
| `TestASecondGameHandOverStandsAtTheOwnCellAndKeepsTheLoadedStrike` | 5 |
| `TestSecondActorTemplateKeysWriteLoadAndPreserveOtherBytes` | 6 |
| `TestReleaseSecondOriginalMissionFileKeepsTheCompanion` | 8 |

Release tests at the release: `TestReleaseSecondOriginalMissionFileKeepsTheCompanion`.

## Open debt

- An old save of ours that the original saved again has lost our values: its hired catapult keeps the record's 0.
- Target choice measures from the edge of a big actor, drawing and casts from one cell of it: they can differ by a cell.
- DIV-4469: a party member once given by a hand-over starts the next mission without the mark; no claim reads it.
