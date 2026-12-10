# A mod's tavern talk with nothing to give plays once, on conditions

## Result

A mod's tavern row that gives no mission and plays a talk of the mod's dialogue folder can now be marked to play
once. The first time the player opens it, while its conditions hold, the talk plays; afterwards the character no
longer sits in the tavern for that row. A save and load neither plays it again nor brings the character back. The
typical use is a talk with the quest giver after a task is won. The mod window's Towns page and the towns tools
set the choice. First game only.

## Authority

- Owner: «разговор в таверне с условиями получения, но без выдачи карты-миссии»; OWNER-RULINGS «Tavern quests».
- `DIV-6103`: a once talk row; `REG-SCN-064` and `TAVERN-023`: the original's zero arm speaks at every visit.
- `DIV-5771`: the mission reports' played marks, which the once mark joins.

## Rules

1. When a once row's conditions hold, its talk plays the first time it is opened, through the mod talk's pages.
2. After that opening the tavern seats the row's talker no more.
3. The played mark is saved in the mod mark beside the mission reports; a SAVE and LOAD neither replay nor lose it.
4. `once` with a mission, without a talk, or not true or false is refused at launch naming mod, file and line.
5. The Towns page shows Plays (At every visit, Once) as one undo step; the towns tools read and write `once`.
6. A row without `once` plays at every visit and hands out its mission as before.

## Code

| kind | its one builder | change |
|---|---|---|
| tavern row reader and writer | `pkg/mod/towns.go` offerTables `:636` | key offerOnce `:331` |
| offer row and its validator | `pkg/town/inn.go` OfferRow `:52`, validateOffers `:408` | two refusals |
| offer test of a building's row | `pkg/game/taverncatalog.go:72` Town.shows | a played once row is not shown |
| tavern talk opener | `pkg/game/inn.go:581` startInnTalk over rowTalk | marks the once row heard |
| campaign report marks in the mod mark | `pkg/game/modreports.go` modReportStore `:38`, `:59`; markedReports `:132` | talk entries |
| towns page offer fields | `pkg/game/mapeditormodtowns.go:432` tavernQuestFields; `pkg/game/mapeditorhandout.go:654` | once choice |

## Proof

| test | rules |
|---|---|
| `TestAOnceTavernTalkPlaysOnceThroughSaveAndLoad` | 1, 2, 3 |
| `TestTavernLayerRefusals` (once with a mission, once without a talk) | 4 |
| `TestOfferTableRefusalsOfTheNewKeys` (once not a flag) | 4 |
| `TestReadWriteTownsPage` (the once toggle, one undo step, saved and read back) | 5 |
| `TestATavernQuestByKeyTalksOnConditionsAndLasts` (its fixture now runs under the mod set) | 6 |

Release tests at the release: none new; `TestReleaseModMissionGuestPlaysAndJoins` stays the install tavern witness.

## Open debt

- A once talk in the second game's inn waits for an owner decision (`DIV-6103` revisit condition).
