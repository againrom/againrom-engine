# A unit picked as a message's speaker lives in the map

## Result

In the map editor, a click on a unit with a message's speaker pick makes that unit the speaker at once, on any map:
a loose map, an install map or a mod mission. No mod, mods folder, picture or name prompt is asked for.
The speaker is kept inside the map file and the game shows the unit's figure for it in every mission played on
that map, also after loading a save. A unit the game cannot show is refused with the true cause.
A speaker with a picture of its own is still added to the mod on the Speakers page.

## Authority

- Owner: «Говорящие которые кастомные, они же и в карту могут записываться?
  Которые не отдельной картинкой. Это свойство карты ведь, просто ссылка на конкретного юнита.»
  A unit speaker with no picture of its own is a map record and needs no mod.
- No DIV row: the original has no map speaker record; the record is Againrom's alone (`docs/MODS.md`).

## Rules

1. A map's speakers record (typeId 102) round-trips in both games' maps; bad rows are refused, nothing written.
2. A speaker pick on a unit no list record shows writes a map row and the line in one undo step, with no mod.
3. The row's number is the lowest of 10000 to 19999 free in the open map and names a row of that map alone.
4. A mission opened on the map, a SAV load included, shows the row as a bound mod record; leaving drops it.
5. A unit the game cannot show is refused with its cause; the wrong "no mod" text is never shown.
6. A unit a list record shows is picked as that record; a picture speaker is still a mod record.
7. The Speakers tab says, in English and Russian, where unit speakers and picture speakers are made.

## Code

| kind | its one builder | change |
|---|---|---|
| ALMX record | `pkg/formats/alm` againromRecords, walkRecordsIn, frameRecord | speakers record added as data |
| map editor record | `pkg/mapedit/editor.go` locate | Againrom type list; `SetMapSpeakers` one edit |
| speaker writer | `pkg/game/modspeakers.go` writeSpeaker | no picture writes the map row |
| speaker catalog | `data.NPCCatalog.WithLayer`, speakerLayer | the map's layer, per mission |
| mission faces | `pkg/game/missionports.go` openMissionDriver | layers the opened map's rows |
| speaker pick | `pkg/ui/mapeditorparampick.go` unitValueAt | one click; the name prompt removed |
| refusal text | `pkg/ui` speakerWhy and the writer's refusal | `editor.speaker.why.nomod` removed |
| words | `pkg/words/text/{en,ru}/strings.toml` | Speakers tab texts |

## Proof

| test | rules |
|---|---|
| `TestMapSpeakersRecordRoundTrip` | 1, 3 |
| `TestSpeakerPickOutsideAModLivesInTheMap` | 2, 3, 4 |
| `TestSpeakerPickBindsTheClickedUnit` | 2 |
| `TestNewSpeakerClickMakesTheUnitTheSpeaker` | 2 |
| `TestUnitSpeakerOfAGoneUnitHasAFaceAcrossLoad` | 4 |
| `TestUnitSpeakerWithNoPictureLoadsAndPlays` | 4, 6 |
| `TestNewSpeakerRefusalStaysOnThePick` | 5 |
| `TestSecondMapClickPicksTheSpeaker` | 5, 6 |
| `TestSpeakerPickOfAShownUnitMakesItsOwnSpeaker` | 6 |
| `TestModSpeakerOnAHostMapMakesTheModFolder` | 6 |
| `TestShippedTablesLackNoID` | 7 |

Release tests at the release: none.

## Open debt

- A map row is named by the unit's label; no editor page renames it yet.
- The Speakers tab texts are checked for presence in both languages, not for their wording.
