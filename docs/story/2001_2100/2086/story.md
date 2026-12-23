# A mod adds a mission of its own to the second game's campaign

## Result

A mod's mission row opens a mission in the second game as in the first. The mission stands on the world map
at its own point, with its own title and text, or opens right after the win before it. It is won, lost,
abandoned and saved like the others, and the campaign goes on after it. The check names what a win opens.
A mod that changes the text of one mission leaves the other cards as they are.

## Authority

- Owner: a mod adds a mission of its own to the campaign of the second game.
- Owner: a state the original's file cannot hold goes over to SAVX.
- `R2-ENGINE-422`: a win adds places, and the first one opens where no town is open.
- `R2-ENGINE-434`, `R2-ENGINE-462`: the map text is found by its key, first occurrence.
- `R2-SESSION-032`, `R2-SESSION-033`: LOAD drops a place its catalogue lacks.

## Rules

1. When a mission is won, the unwon missions that mods play after it join the open places before the shipped ones.
2. When a link leads from the won mission, its target opens at once, also over a town.
3. When an added mission has a `map-point`, it stands there; else beside the mission it plays after.
4. When an added mission has a title or a briefing, its card shows them.
5. When a mod's map text holds some sections, the install's others stay; one the lookup cannot find is refused.
6. When an added place is open or played, the save is SAVX, and LOAD brings the place back.
7. When a row asks for a number above 127, a guest party or a point the map lacks, the launch refuses it.
8. When the check reports a win, the campaign stands where the row or its link says, whatever the number.
9. When a changed mod dropped the mission, a town LOAD takes its place away and names it on the Load page.
10. When the editor saves a mod with one `after` row, it reads the campaign the game reads.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign missions of mods | `setModMissions` in `pkg/game/modmission.go` | `checkBankMission`, the bank's last number |
| win of a mission | `finishWin` in `pkg/game/winfinish.go` | the bank row set takes links and exits of mods |
| departure of the second campaign | `depart` in `pkg/game/secondcampaign.go` | exits of mods as data |
| world-map record and card | `worldMapEntryBuilder` in `pkg/game/worldmap.go` | one placement and one wording for both games |
| section of a keyed text | `withTextSection` in `pkg/game/installtext.go` | a mod's map text is folded in through it |
| check of a win | `AdvanceLine` in `pkg/game/frontend.go` | `missionBefore` places the campaign |
| save and town LOAD | `exceedsSAV`, `decodeOriginalSource` in `pkg/game` | places outside the catalogue |
| editor's route check | `checkMissionRoute` in `pkg/game/mapeditorpackage.go` | the install's campaign |

## Proof

| test | rules |
|---|---|
| `TestSecondCampaignTakesTheExitsOfMods` | 1, 2, 3, 4, 5, 6, 7, 8, 9 |
| `TestReleaseSecondGamePlaysTheMissionsOfAMod` | 1, 3, 4, 5, 6, 8, 10 |

## Open debt

- A guest party in the second game needs a place for the waiting party at the world map.
- A replacing row with a party passes launch there and cannot open from the map, for the same older cause.
- Two added missions without `map-point` that no `after` places stand at one point beside town 1.
