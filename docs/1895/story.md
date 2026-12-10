# A tavern row speaks through the mod's own speaker: face, running figure and editor choices

## Result

A mod's tavern talk can now be spoken by one of the mod's own speakers instead of an installed character.
Its face shows in the talk, the left panel and a report played there; its cell runs the figure it chooses.
The map editor picks a tavern row's speaker from the mod's speakers and a speaker's tavern figure.
A speaker the mods lack or a figure the tavern does not draw stops the launch at the mod, file and line.

## Authority

- Owner: «настройка говорящего (хотя бы имя и портрет + экипировка)»; «настроить спрайт бегущего в
  прямоугольнике»; «Запускай»; OWNER-RULINGS «Tavern quests» stays in force.
- `TAVERN-TALKPIC-016`: the talk cell draws HeroMage or HeroFighter for a Hero object, else Unit<n>.
- `TOWN-470`: the inn sheets that ship; `TAVERN-TALKSTATS-017`: the face figure below the left panel.
- DIV-6108: a tavern row's mod speaker, its face and talk-cell figure; no worn items.
- DIV-5799: a report's giver is the talk row's speaker; DIV-1408: a missing sheet draws the cell's ground.

## Rules

1. When a tavern row with a talk dialogue names `speaker`, pages naming no speaker show that record's face.
2. When a tavern row names `speaker`, its talk cell draws the record's `figure` sheet; none draws the ground.
3. When a tavern row names `speaker`, the left panel shows its face and a report of its mission has it as giver.
4. When a row's `speaker` is no record of a loaded mod, the launch is refused at the mod, file and line.
5. When a record's `figure` is not a sheet the tavern loads, the launch is refused at its line.
6. When a row names `speaker` without `talk`, or a value outside 20000 to 99999, the launch is refused.
7. When the Towns page sets a row's speaker, it offers the mod's records and refuses another number.
8. When the Speakers page sets `figure`, it offers the tavern's sheets; None writes no key.
9. When a tavern row names a record, the Speakers page refuses to remove it, naming the towns file.
10. A row without `speaker` and a record without `figure` read, write and play as before.

## Code

| kind | its one builder | change |
|---|---|---|
| tavern row reader and writer | `pkg/mod/towns.go` offerTables | `offerSpeaker` key of the tavern table |
| speaker records | `pkg/mod/speakers.go` ParseSpeakers, apply, speakerSourceRows | `figure` field; `TavernFigure` |
| tavern figure composer | `pkg/game/inn.go` innActor; `towntavernart.go` LoadTownTavernArt | mod record arm; `tavernSheets` |
| report and talk player | `pkg/game/modreports.go` pagesTalk, reportGiverOf | giver is `Town.tavernTalker` |
| mod data check | `pkg/game/moddata.go` speakers applier | `checkSpeakerFigures`, `checkRowSpeakers` |
| Towns page fields | `pkg/game/mapeditormodtowns.go` tavernQuestFields | `offerSpeakerField` |
| Speakers page fields | `pkg/game/mapeditormodspeakers.go` speakersFields | `speakerFigureField`; tavern-row use |

## Proof

| test | rules |
|---|---|
| `TestATavernRowSpeaksThroughAModSpeaker` | 1, 2, 3, 4, 5 |
| `TestTavernLayerRefusals` | 6 |
| `TestReadWriteTownsPage` | 7, 9 |
| `TestModSpeakersPageEditsSpeakers` | 8 |
| `TestATavernQuestByKeyTalksOnConditionsAndLasts` | 10 |

Release tests at the release: `TestReleaseTavernDialogueDressesTheStockUnitItsSpeakerAnswersFor`,
`TestReleaseTavernRosterOnAReloadedTownSave` (the install's talkers unchanged).

## Open debt

- Worn items on a mod speaker: no tavern sheet takes them; needs an owner decision on a composed figure.
