# A unit of a mod's map is its own speaker

## Result

A mod author makes a unit of the map the speaker of a message or dialogue line, and the line shows that
unit as he is: his own figure in what he wears now, or a creature's info picture. When the unit is dead or
gone, the line shows his figure with nothing worn, never another unit. The map editor's speaker pick and
make speaker bind the unit without asking for a picture, and the editor's MCP tools take a unit as the
speaker. A record that already holds a picture keeps it for where no figure of the unit can be drawn.

## Authority

- Owner: «Я бы просто взял так, что говорящим можно назначить самого юнита!
  То есть прям его картинку брать.
  И если он умер, то фолбечить на его пустое тело». The empty body is read as the unit's own
  figure with no worn items; the code offered no better reading.
- A mod feature with no ROM1 counterpart: no divergence row.

## Rules

1. A line naming a record bound to a living unit of the mission's map shows that unit and his worn set now.
2. Units of one class bound to their own records each show their own figure.
3. A dead or gone unit's record shows his placement figure with nothing worn, a creature its class picture.
4. A bound record's picture is drawn only where no unit figure is composed; the trait search is never asked.
5. A bound record needs no picture; the mods' loader, the game and the editor's save take it.
6. The speaker pick and make speaker bind the clicked unit with no picture; the saved mod reads it back.
7. write_message and write_dialogue take speaker_unit and name the unit's own record.

## Code

| kind | its one builder | change |
|---|---|---|
| speaker face | `speakerResolver.SpeakerFace` `pkg/game/speakers.go:139` | arm `boundFace` (:116) ahead of the trait search, chosen by `NPCFace.Unit` |
| unit figure, creature picture | `composeUnitFigure` `figures.go:203` via `speakerFigure` (:39); `classPortrait` `portrait.go:159` | unchanged; `speakerActor.figure` shared with `liveFigure` (:90) |
| bound unit lookup | `speakerCast.unit` `pkg/game/speakerunits.go:115`, `newSpeakerUnits` (:64) | new: placements by unique script number, live entity by `MapUnitID` |
| speaker record | `mod.ParseSpeakers` `pkg/mod/speakers.go:58`, `MergeSpeakers` (:170), `speakerLayer` `modspeakers.go:49` | picture optional when bound; `NPCFace.Unit` |
| record writer | `writeSpeaker` `pkg/game/modspeakers.go:273` | no picture for make speaker (`AddUnitSpeaker` :215, `UnitSpeakerRecord` :228) |
| unit number | `speakerUnitID` `modspeakers.go:120`, `boundSpeaker` (:149) | `speakerUnitNumber` gives a unit with number 0 or a shared one a free number (`Editor.NumberUnit`), with its record in one undo step |
| speaker pick, prompt | `unitValueAt` `pkg/ui/mapeditorparampick.go:226`, `speakerPromptStep` `mapeditorspeakeradd.go:69` | a shown unit is bindable; no picture question |
| message, dialogue write | `commandWriteMessage` `pkg/ui/mapeditorcommandedits.go:167`, `commandWriteDialogue` (:217) | `unitSpeakers` (:388) resolves `speaker_unit` |

No second builder: the bound arm composes through the two existing compositors and caches; the record is the
existing speakers row with its existing `map` and `unit` keys. Order: live unit, placement figure with
nothing worn, record picture, empty pane. The picture is a snapshot of the same unit, so it stands last.

## Proof

| test | rules |
|---|---|
| `TestBoundSpeakersOfOneClassShowEachTheirOwnUnit` | 1, 2 |
| `TestBoundSpeakerShowsTheWornSetOfNow` | 1 |
| `TestDeadBoundSpeakerShowsHisBareFigure` | 3 |
| `TestBoundSpeakerRecordWithAPictureStillDraws` | 4 |
| `TestUnitSpeakerWithNoPictureLoadsAndPlays` | 5 |
| `TestModSpeakerClickAndNameWriteTheUnitsRecord`, `TestSpeakerPickOfAShownUnitMakesItsOwnSpeaker` | 6 |
| `TestNewSpeakerClickAndNameWriteTheRecordWithNoPicture`, `TestNewSpeakerEmptyNameTakesTheUnitsName` | 6 |
| `TestMCPWritesTakeAUnitAsTheSpeaker` | 7 |

Each fails on base fea7be9c2 under `go test -overlay` over base copies of the changed sources; the lines are in
`review/story1872-unit-speaker/NOTES.md`.

Release tests at the release: `TestReleasePlacedSpeakerKeepsHisWornSetAfterLoad`,
`TestReleasePlacedLancerSpeakerDrawsHisRowClassFreshAndAfterLoad`, EN and RU.

## Open debt

- No focused save and load of a bound line: a load reopens the mission through `openMission`, which builds
  the bound lookup from the save's units; the release tests above cover that route for placed speakers.
