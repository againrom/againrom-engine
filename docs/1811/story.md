# Any placed unit with a face can be picked as a dialogue speaker

## Result

In the map editor of a mod's map, in either game, a unit that no speaker record shows can still be picked as a
dialogue's speaker. The pick offers a new speaker. Leave its name empty and the editor writes a speaker record of the
mod for that unit, named by the unit's label, with the picture the unit window shows for it. The record and its picture
are one undo step, and the dialogue then shows that unit. A unit the game cannot show stays refused, with its reason.

## Authority

- Owner: «любой размещённый юнит с лицом можно выбрать говорящим, его вид как в окне юнита».
- `DLG-SPEAKER-022`, `DLG-SPEAKER-023`: a speaker is the first live actor that passes the record's terms, and the terms
  hold no placement, so no installed record singles out a unit another unit passes first. A mod's record bound to the
  unit by its script number does, and shows its own picture.
- DIV-5485: the second game takes the first game's matching.

## Rules

1. A unit no record fits, or that another unit is shown first for, is made a speaker by an empty name at the prompt.
2. The record is bound to the unit by its script number; the pick then answers that record for that unit alone.
3. The picture is the one the unit window shows, cut as the dialogue pane cuts a face.
4. The record and its picture are written in one step; one undo removes both.
5. A unit with no own script number, one down at start, one from the starting hero or on the border stays refused.
6. A second-game map does the same through the same writer; a typed name and a chosen picture work as before.

## Code

| kind | its one builder | change |
|---|---|---|
| speaker pick and refusals | `pkg/game/mapinspectionnpc.go` UnitSpeaker | none |
| mod speaker record writer | `pkg/game/modspeakers.go` writeSpeaker | second entry, the unit's look as data |
| speaker look | `pkg/game/mapinspectionunitsettings.go` UnitSettings | read by the new entry |
| new-speaker prompt | `pkg/ui/mapeditorspeakeradd.go` speakerPromptStep | empty name asks the host |
| second-game seams | `pkg/game/mapeditrow.go` editRows | second row offers the two speaker seams |

## Proof

| test | rules |
|---|---|
| `TestModSpeakerOfAUnitNoRecordFitsTakesTheUnitWindowLook` | 1, 2, 3, 4 |
| `TestModSpeakerOfAUnitAnotherUnitFitsFirst` | 1, 2 |
| `TestModSpeakerOfACreatureTakesItsInfoPicture` | 1, 3 |
| `TestModSpeakerOfAUnitStillRefusesWhatTheGameCannotShow` | 5 |
| `TestSecondModSpeakerOfAUnitTakesTheUnitWindowLook` | 1, 2, 3, 4, 6 |
| `TestNewSpeakerEmptyNameTakesTheUnitsLook`, `TestNewSpeakerEmptyNameRefusedKeepsThePrompt` | 1, 6 |
| `TestEditRowsHoldBothFormats` | 6 |

Release tests at the release: `TestReleaseSpeakerPickOffersEveryUnitWithAFaceItsLook` (census, no assertion on counts).

## Open debt

- Apply of the message window writes the pick later, as its own undo step; the record is written when the speaker is
  made. Joining them waits for the message window lane.
- A creature whose class composes a figure has no info picture and stays refused for want of a picture.
- Demanding the empty name is the only way to the new route; a button for it waits for an owner decision.
