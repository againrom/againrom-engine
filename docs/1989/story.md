# Speaker rows have one builder and one check path

## Result

A mod's speaker records and the map's own speakers record are laid over the one NPC catalog through one function, so a
fix to the figure check or the picture size rule reaches both. The writer of a made speaker takes its common checks
once and then writes the map row or the mod record. Map and mod bytes, and what a player sees, are unchanged.

## Authority

- Owner: «Делай не спрашивай»; architecture audit 977ce051, row 4 (speaker records).

## Rules

1. Both sources become `mod.Speaker` records and pass `speakerSourceLayer`: the figure check, then `speakerLayer`.
2. A map's row holds no figure, so the check passes it; a mod's figure the tavern does not load is still refused.
3. A picture is decoded by `decodeSpeakerPicture` alone, for either source.
4. `writeSpeaker` checks the gate, name and unit number once; `writeMapSpeaker` and `writeModSpeaker` only write.
5. Unit renumbering (`speakerUnitNumber`) and the mod requirement stay where they were.

## Code

| kind | its one builder | change |
|---|---|---|
| speaker catalog layer | `speakerSourceLayer` in `pkg/game/modspeakers.go` | `setModSpeakers` and `mapSpeakerCatalog` both call it |
| speaker write | `writeSpeaker` | the two tails became `writeMapSpeaker` and `writeModSpeaker` |

## Proof

| test | rules |
|---|---|
| `TestSpeakerPickOutsideAModLivesInTheMap` | 1, 2, 3, 4, 5 |
| `TestSpeakerPickNumberAndRecordUndoTogether` | 4, 5 |

Both, and the rest of the speaker tests, pass unchanged.

## Open debt

- The map row still passes through `mod.Speaker`; a ROM2 speaker is one more row of either source.
- `writeSpeaker` still dispatches on the picture being given.
