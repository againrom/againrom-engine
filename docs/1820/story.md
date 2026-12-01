# Second-game multiplayer and computer units follow the answered checks

## Result

In the second game a multiplayer character is now saved to its file when it earns experience, at most once every
fifteen seconds. Every route search of the computer units, near ones and those of large units too, asks its stop
questions once per two steps. Groups choose between equal targets in the order the world keeps and a save restores.
A badly hurt caster with Teleport and a sight of 1 teleports on its own cell, and one with sight 0 goes to the map
edge. The first game is unchanged.

## Authority

- Owner: «было бы полезно для мультиплеера» and «поисследовать и внедрить».
- `R2-ENGINE-2170` (High / Medium), `R2-ENGINE-2171` (High / Medium): an award with a nonzero amount saves when more
  than 15000 ms passed since the last character write; every write sets that time first.
- `R2-ENGINE-2172`, `R2-ENGINE-2173` (High / Medium): one stop test per pair of half passes in every arm.
- `R2-ENGINE-2174`, `R2-ENGINE-2175` (High / Medium): guard radius byte 5, setter replaces only when larger; equal.
- `R2-ENGINE-2176` (High / Medium): candidates in world list order, a strictly lower score replaces.
- `R2-ENGINE-2177`, `R2-ENGINE-2178` (High / Medium): back-off by byte(ScanRange - 1), no sight compare.
- DIV-5272, DIV-5273, DIV-5276, DIV-5258, DIV-5309 narrowed; DIV-5554 and DIV-5555 written.

## Rules

1. In the second game a session experience award writes the character file when more than 15 seconds have passed.
2. Every character write, the map end and a Shop deal included, sets the time that gap is measured from.
3. Every second-game route search tests its goal once per pair of generations.
4. A second-game group lists candidates in world list order, and a restored order keeps its choice.
5. A second-game back-off casts Teleport byte(ScanRange - 1) cells away, a sight of 1 on its own cell.
6. The first game's saves, searches, candidate order and back-off are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| character save | `pkg/game/mapsession.go` writeSession | autosave gate; time set at every write |
| route search | `pkg/sim/route.go` canonicalRoute | pair test in every arm |
| scan radius test | `pkg/sim/guardarm.go` postCandidates | equal, no change |
| group target choice | `pkg/sim/engage.go` groupCandidates | world list sweep from a profile field |
| back-off cast target | `pkg/sim/withdraw.go` teleportEscape | byte reach, no reach test |
| world unit list | `pkg/sim/actortraversal.go` | candidate sort in list order |

## Proof

| test | rules |
|---|---|
| `TestSessionExperienceWritesTheFileAfterMoreThanFifteenSeconds` | 1, 2, 6 |
| `TestSecondSearchStopsOncePerPairInEveryArm` | 3, 6 |
| `TestSecondGroupCandidatesFollowTheWorldListOrder` | 4, 6 |
| `TestSecondBackOffCastsAtTheByteBelowScanRange` | 5 |

Release tests at the release: the second game's route and group witnesses.

## Open debt

- Release hash witnesses of the second game need an install at the release: a near search may end a step later.
