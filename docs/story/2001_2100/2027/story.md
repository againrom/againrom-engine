# A tavern quest is authored whole in the mod window

## Result

A modder sets a tavern quest's payment on the Towns page: the gold its mission pays when won.
The speaker choice is a strip of the figures the tavern draws. In the Dialog window each line's
text is edited in every language, and a WAV file of the computer is imported as the mod's sound.
Deleting the row takes its dialogue and its own voice out in one undo step.

## Authority

- Owner: OWNER-RULINGS «Tavern quests»; BACKLOG «Tavern and quest authoring form in the mod window».
- Owner ruling «Every feature serves play»: every field writes a file the loader reads.

## Rules

1. When the Towns page sets Payment, the named campaign mission row gets it and the row shows it.
2. When a row names no campaign mission row of the mod, its Payment refuses with the page's words.
3. A quest row written on the page with dialogue, voice, key, payment, lifetime and conditions loads the same.
4. The Towns page picks the row's speaker from the mod's records by the pictures of their figures.
5. The Dialog window edits a line's text per language and imports a WAV file as its voice.
6. Deleting the row removes its dialogue file and a voice only that dialogue played, one undo step.

## Code

| kind | its one builder | change |
|---|---|---|
| tavern quest row fields | `pkg/game/mapeditormodtowns.go` tavernQuestFields | payment field; figure strip |
| tavern quest row value | `pkg/game/mapeditorhandout.go` tavernQuestValue | payment writes the mission row's `Payment` |
| tavern row deletion | `pkg/game/mapeditorhandout.go` editOffer; `mapeditorgraphrefs.go` dropTalkDialogue | drops the dialogue and its voice |
| dialogue line fields | `pkg/ui/mapeditordialogue.go` dialogFields, dialogPull | text per language; voice import button |
| dialogue voice import | `pkg/game/mapinspectiondialogue.go` ImportVoice | imports into `files/common/sfx/voice` |
| picture strip | `pkg/game/mapeditormodtowns.go` offerSpeakerField | figures from `tavernPicture` and `tavernSheets` |
| payment bound | `pkg/mod/missions.go` MaxMissionPayment | exported bound |

## Proof

| test | rules |
|---|---|
| `TestATavernQuestMadeOnTheTownsPageRoundTrips` | 1, 2, 3, 4, 5 |
| `TestDeletingATavernQuestRowRemovesItsFiles` | 6 |

Release tests at the release: none; the page and the Dialog window are editor surfaces.

## Open debt

- A hero-variant text in another language is not edited in the Dialog window; the line's own text is.
- A voice import over a held file shows the refusal in the window's note, not the mod window's question.
