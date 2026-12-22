# A mod mission plays its report in town once after the win

## Result

A mod mission can name a report, a dialogue of its own map. After the mission is won, the next visit to the
tavern, or the inn in the second game, plays the report once without loading a map. A later visit opens the room
as before, also after saving and loading. The map editor's Missions page picks the report from the map's
dialogues by name. A mission without a report and an older mod behave as before.

## Authority

- Owner: «a mod mission may name a report dialogue ... plays once on the next visit to the town place the mod
  names ... never plays again, also after SAVE and LOAD».
- DIV-5771: the report, its place and its played mark are authored mod behaviour; no claim covers a talk the
  tavern or the inn opens on entry.

## Rules

1. After the win of a mission whose row names a report, the first visit to the talk room plays its pages once.
2. A later visit to the talk room opens the room and plays nothing.
3. The waiting and the played report survive a town SAVE and LOAD in both games.
4. The Missions page offers None and the map's dialogues by name; the chosen name is written into the row.
5. A row without a report wins, saves and visits the talk room exactly as before.
6. A report naming a missing dialogue, a dialogue with replies, a bad place, or a row without a map is refused.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row reader and writer | `pkg/mod/missions.go` ParseMissions, `missionwrite.go` missionPairs | keys report and report-place |
| dialogue | `pkg/mod/dialogue.go` ParseDialogue | Pages: the nodes a talk without choices shows |
| talk text | `pkg/mod/talktext.go` TalkParts | one part per page; TalkText builds through it |
| town talk | `pkg/game/inn.go` startInnTalk | plays the report as a loaded payload |
| room entry hook | `pkg/game/townsquare.go` townHooks, `towns/*.json` | mission-report last in the tavern and inn enter steps |
| per-campaign mark | `pkg/game/worldcarriers.go` worldCarrierSet, `modmark.go` modMark | one carrier row; the mark's reports |
| editor mission form | `pkg/game/mapeditormodfields.go` modFields, editPackageField | report choice field |

## Proof

| test | rules |
|---|---|
| `TestModMissionReportPlaysOnceInTheFirstGameTavern` | 1, 2 |
| `TestModMissionReportPlaysOnceInTheSecondGameInn` | 1, 2 |
| `TestModMissionReportMarkSurvivesFirstGameSaveAndLoad` | 2, 3 |
| `TestModMissionReportMarkSurvivesSecondGameSaveAndLoad` | 2, 3 |
| `TestEditorMissionFormWritesTheReportByNameInTheFirstGame` | 4 |
| `TestEditorMissionFormWritesTheReportByNameInTheSecondGame` | 4 |
| `TestModMissionWithoutAReportOpensTheTavern`, `TestModMissionWithoutAReportOpensTheSecondGameInn` | 5 |
| `TestModMissionWithoutAReportWritesNoReportMark` | 5 |
| `TestMissionReportNamesADialogueOfItsMapFolderAndReadsItsPages`, `TestMissionReportRefusals` | 6 |
| `TestMissionWriterWritesTheReportByNameAndReadsItBack`, `TestTalkPartsWritesOnePartPerPage` | 4, 5 |

Release tests at the release: none.

## Open debt

- Voice files per report line: not built.
- The giver figure beside the report: not built.
