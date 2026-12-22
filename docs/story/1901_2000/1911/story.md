# A mission's task and its sub-objectives in both games, one builder

## Result

A mod author sees the briefing and every sub-objective of a map on the editor's Map panel, in either game,
and adds, edits, reorders and removes sub-objectives there. A trigger opens, completes or fails a
sub-objective with one action that both games share. In play the Task window shows the briefing and below
it each opened sub-objective with its mark, and the marks survive a save and a load. A first-game map
without sub-objectives looks and plays as before.

## Authority

- Owner: «Следующей правкой добавляем поддержку подзаданий и стараемся сделать один построитель и в rom1/rom2».
- Owner: «Подзадания уже есть в rom2 ... показ подзаданий зависит от триггеров вроде. Но общее задание есть всегда».
- R2-ENGINE-046, R2-ENGINE-888, R2-ENGINE-890: instant 36 sets objective n; a row shows while its state is nonzero.
- DIV-6220: the first game runs action 36 and reads its sub-objective pages; DIV-6221: its marks from radiob.256.

## Rules

1. When a map has task pages, the Map panel shows the Briefing line, one line per sub-objective and an add line.
2. When a sub-objective is added, edited, moved or emptied, the store the game reads holds the new rows.
3. When a trigger sets a sub-objective's state, both games store it as the second game's instant 36 does.
4. When a sub-objective's state is nonzero, the Task window lists it below the briefing with its mark.
5. When a first-game map has no sub-objective pages, the Task window shows the briefing alone.
6. When the game is saved and loaded, every sub-objective state is as it was.
7. When a sub-objective moves or is emptied, each action 36 follows it; the trigger of a removed one is named.

## Code

| kind | its one builder | change |
|---|---|---|
| mission text read | `pkg/game/questobjectives.go:52` missionTextPages.page | briefing and sub-objectives, sections or pages |
| Map panel line | `pkg/ui/mapeditormappanel.go:140` panelLines | sub-objective and add lines, page links |
| text page editor | `pkg/ui/mapeditorworkspace.go:377` openPage, `pkg/game/mapmessagestore.go:297` | order field |
| task page store | `pkg/game/mapmessagestore.go:737` setObjective, `:788` editObjective | actions follow, one Undo |
| trigger action row | `pkg/scriptprofile/ops.go:606` objectiveRow | one row in both action tables |
| objective state store | `pkg/sim/scenariobank.go:71` writeObjectiveSlot | objectiveStores row; own span, form OBJ1 |
| objectives panel | `pkg/game/questobjectives.go:128` missionObjectives, `pkg/ui/questobjectives.go:86` | first game on |
| SAV record | `pkg/game/currentscriptprogram.go:47` captureCurrentScriptProgram | Objectives field |

## Proof

| test | rules |
|---|---|
| `TestMapPanelLinesStateTheMapAndOpenTheirPlace` | 1 |
| `TestMapPanelListsAndEditsTheSubObjectivesOfBothGames` | 1, 2, 3, 7 |
| `TestSecondGameObjectiveModeStoresAndNotifications` | 3, 6 |
| `TestScriptOpRowsAreTheSecondGameOps` | 3 |
| `TestSecondGameObjectiveRowsPerState` | 4, 5 |
| `TestObjectivesAndOutcomeAnswersPerGame` | 4 |
| `TestCurrentScriptProgramSAVCyclesAndNextPass` | 6 |

Release tests at the release: `TestReleaseSecondMapObjectiveWiring`,
`TestReleaseSecondOriginalMissionFileKeepsTheObjectiveSlots`, `TestReleaseModInstallFilesDrawPlayAndPrintTheModsFiles`,
`TestReleaseSecondModInstallFilesDrawPlayAndPrintTheModsFiles`.

## Open debt

- The first game drops events 253 and 254; a first-game notice for them waits for an owner decision.
