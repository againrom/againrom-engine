# A mod mission report speaks its voices and shows its giver

## Result

A mod dialogue page can name a voice: a WAV sound of the mod's files folder. A mission report plays each page's
voice in the tavern, or the inn in the second game; the next page, Escape or leaving the talk stops it. The report
shows the NPC of the tavern or inn row that hands the mission out. The map editor's Dialog window picks a line's
voice from the mod's WAV files by name, with None. A page without a voice, an older mod and every install talk
behave as before. A voice naming a missing or unreadable sound is refused at launch with its file and line.

## Authority

- Owner: «a mod dialogue page may name a voice file ... the report shows its giver».
- DIV-5798: a page's voice and new sounds under `sfx/voice/`; `DLG-SOUND-028` covers only the install pager's
  `sound=` tag.
- DIV-5799: the giver beside the report; no claim covers a report.

## Rules

1. A dialogue node's `voice` names a WAV under `sfx/`; the writer writes it and the reader reads it back.
2. A report page with a voice plays it through the town speech path in both games; the next page stops it.
3. A report shows the NPC of the first talk row for its mission the offer builder admits where it plays; else none.
4. The Dialog window offers None and the mod's WAV files by name; the choice is written into the dialogue file.
5. A report without voices plays no voice; a row without a report and every install talk behave as before.
6. The launch refuses a voice naming no sound of the same mod, or one the sound loader refuses, with file and line.

## Code

| kind | its one builder | change |
|---|---|---|
| dialogue reader and writer | `pkg/mod/dialogue.go` ParseDialogue, `dialoguewrite.go` layDialogue | key voice |
| mod files layer | `pkg/game/modfiles.go` serveInstallFiles | new sounds under `sfx/voice/`; checkDialogueVoices |
| town speech path | `pkg/game/speech.go` townSpeechSource, townSpeechPath, startTownVoice | a loaded talk's voices |
| town talk | `pkg/game/inn.go` startInnTalk | request carries voices and giver |
| report talk | `pkg/game/modreports.go` reportTalk | giver's face on pages naming no speaker |
| offer list | `pkg/game/innoffers.go` innOffers, read by each town campaign adapter's reportGiver | picks the giver |
| tavern talk detail | `pkg/game/townshell.go` renderTavernTalkDetail | draws the giver's figure |
| editor dialogue window | `pkg/ui/mapeditordialogue.go` dialogFields, dialogRows, dialogPull; host `pkg/game/mapinspectiondialogue.go` DialogueVoices | Voice choice of the mod's WAV files |

## Proof

| test | rules |
|---|---|
| `TestDialoguePageVoiceWritesAndReadsBack` | 1, 6 |
| `TestModReportPagesSpeakTheirVoicesInTheFirstGameTavern` | 2 |
| `TestModReportPagesSpeakTheirVoicesInTheSecondGameInn` | 2 |
| `TestModReportShowsItsGiverInTheFirstGameTavern` | 3 |
| `TestModReportShowsItsGiverInTheSecondGameInn` | 3 |
| `TestDialogueWindowWritesALineVoiceByNameAndReadsItBack` | 4 |
| `TestModReportWithoutVoicesSpeaksNothing`, `TestModMissionWithoutAReportOpensTheTavern` | 5 |
| `TestModCheckRefusesAVoiceTheModDoesNotCarry` | 6 |

Release tests at the release: none.

## Open debt

- The in-map trigger dialogue does not play voices: it is built by its own page builder, not the town talk.
- The Dialog window serves first-game maps only, so its test runs on a first-game map.
