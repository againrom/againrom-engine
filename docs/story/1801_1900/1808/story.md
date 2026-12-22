# A speaker is picked by map click on second-game maps

## Result

On a second-game map, a dialogue card's speaker can be picked by clicking a placed unit, as on a first-game map. The
card shows the speaker's look, and Apply writes the pick into the dialogue. A unit no speaker record shows is refused
with the reason in words. The second-game message window opens for the pages the mission text holds.

## Authority

- Owner: «сперва достигаем паритета по этим пунктам в rom2 редакторе» — the second-game editor gets what the
  first-game editor has; the second game is profile data of the shared builder.
- R2-ENGINE-051: a part header's `npc=` reads a decimal speaker ID.
- DIV-5458: the second game takes the first game's speaker rule for lack of evidence of its own.

## Rules

1. A click on a placed unit of a second-game map fills the open message card's speaker with the record that shows it.
2. The card shows the picked speaker's look, from the builder the first game's speaker list uses.
3. Apply writes the pick as the part header's `npc=` of the second game's mission text.
4. A unit no record shows is refused with the first game's reasons, and the card keeps its speaker.
5. The first game's speaker pick is as before.

## Code

| kind | its one builder | change |
|---|---|---|
| speaker pick and refusals | `pkg/game/mapinspectionnpc.go` UnitSpeaker | none |
| speaker look | `pkg/game/speakers.go` speakerResolver | none |
| speaker field and writer | `pkg/game/mapmessagepages.go` MessageFields, SetMessage | none |
| message window seam | `pkg/game/mapeditrow.go` editRows | second row offers the message window seam |
| unit window | `pkg/game/mapinspectionunitsettings.go` UnitSettings | none |

## Proof

| test | rules |
|---|---|
| `TestSecondMapClickPicksTheSpeaker` | 1, 3, 4 |
| `TestSecondUnitSpeakerIsPickedWithItsLookAndWritten` | 1, 2, 3 |
| `TestSecondUnitNoSpeakerShowsIsRefusedWithItsReason` | 4 |
| `TestPickedSpeakerWritesTheListsMarkup`, `TestUnitSpeakerIsTheRecordThatShowsTheUnit` | 5 |
| `TestEditRowsHoldBothFormats` | 5 |

Release tests at the release: none.

## Open debt

- The second game's creatures with a class portrait are not covered by a fixture; the class of the fixture's creature
  composes a figure.
- The message window on second-game maps also opens other message actions; their parts are not tested here.
