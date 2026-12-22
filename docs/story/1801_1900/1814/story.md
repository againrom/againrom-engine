# The second game's relations cover all 70 Players

## Result

In the second game a relation between sides holds for every Player from 1 to 69, in play, from the map's roster
under the second game's script, and across a SAVE and LOAD; the first game keeps its 50 Players. The width is game
profile data, so the relation table, the per-Player settings, the Player's group and the editor's player choices
follow it. A first-game World keeps its bytes and its hash, and a second-game World naming no Player from 50 on keeps
its bytes. A Player number at or past the width is ignored; what the original does there is Unknown.

## Authority

- `R2-ENGINE-1794`, `R2-ENGINE-2073`: the second game's session matrix is 70 by 70, joined over columns 1 to 69.
- `AI-DIPLO-004`: the first game's matrix is 50 by 50.
- DIV-4170 and DIV-4350 (amended): the SAV writes and reads the whole 70 by 70 matrix.
- DIV-5510: a Player number at or past the width. DIV-5501: the Player's group range.

## Rules

1. In the second game a relation (the map's roster too), purse, formation, healing and casting hold for Players 1-69.
2. A second-game SAV writes the whole 70 by 70 matrix and a LOAD gives it back, also read from the records alone.
3. A first-game World keeps its bytes and hash; a second-game World using no Player from 50 on keeps its bytes.
4. The Player's group and the editor's player choices cover Players 1 to 49 in the first game, 1 to 69 in the second.
5. A Player number at or past the game's width is ignored: a write changes nothing and a read gives the default.

## Code

| kind | its one builder | change |
|---|---|---|
| game profile | `pkg/scriptprofile/profile.go` Profile.Players | width 50 and 70 as data |
| relation table | `pkg/sim/relations.go` relationTable | width from the profile; map roster too |
| World byte form | `pkg/sim/wideplayersbinary.go` WPL1 in the encodeInto chain | Players 50 to 69 only when set |
| engine document | `pkg/sim/currentrom2policy.go` CurrentROM2Policy | outer cells as WideStances |
| SAV record writer | `pkg/formats/sav/engine_form.go` worldForm | ProfileKeeps.Stances, the whole matrix |
| SAV record reader | `pkg/formats/sav/session.go` SessionState | the whole side by side matrix |
| Player's group resolver | `pkg/scriptprofile/ops.go` Profile.PlayerGroupOf | bound by the width |
| editor's player choices | `pkg/game/mapinspectionscriptchoices.go` scriptTargets | bound by the width |

## Proof

| test | rules |
|---|---|
| `TestSecondGameRelationCoversPlayersSixtyAndSixtyOne`, `TestRosterRelationFollowsTheGameWidth` | 1, 3 |
| `TestSecondMissionSaveKeepsTheRelationOfPlayersSixtyAndSixtyOne` | 1, 2 |
| `TestTheSecondGameSessionReadsByPosition` | 2 |
| `TestFirstGameRelationKeepsItsWidthAndHash`, `TestMarshalledBytesArePinned` | 3, 5 |
| `TestPlayerGroupFollowsTheWidth`, `TestPartyHeroesGroupCompilesOnlyWhereTheBindingResolvedAParty` | 4, 5 |

Release tests at the release: `TestReleaseSecondMissionSaveAutoCastChangedBlocking`,
`TestReleaseSecondMapPlayerEditSavesAndReloads`.

## Open debt

- The matrix's offset inside the second game's session block remains inference (DIV-4170).
- On a LOAD a purse of Player 50 or more comes back only through the Player records, not the session block.
- The original's handling of a Player number at or past 70 is Unknown (DIV-5510).
