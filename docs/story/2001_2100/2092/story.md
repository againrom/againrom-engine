# A network map of the second game closer to the original

## Result

On a network map the units no longer answer aloud when they are chosen or sent somewhere. The names over units can
be hidden and shown with Ctrl+K or with a row of the game options. A hero whose body was raised by a spell can
return as usual. The character file is written at once when the hero learns a spell, gains a statistic or learns
more of a creature. The cards of a new map still start closed, because the owner builds no unproved part of that.

## Authority

- Owner (board): add the switch of the names; on by default, kept with the other settings, in both games.
- Owner (`DIV-5119`): the card of the second game follows the claims; a Medium writer is not built.
- Voices: `VIDEO-068`, `R2-ENGINE-719`, `R2-ENGINE-720`.
- Quest card and messages: `R2-ENGINE-911`, `R2-ENGINE-4120`, `R2-ENGINE-4121`, `R2-ENGINE-5523`.
- Return: `R2-ENGINE-5771`. File: `R2-SESSION-416`, `R2-ENGINE-772`, `R2-ENGINE-1272`, `R2-ENGINE-4444`.
- Switch: `R2-ENGINE-1180`, `R2-ENGINE-1195`. Rows: `DIV-7187`, `DIV-7188`, `DIV-7189`.

## Rules

1. On a multiplayer map no voice answers a selection, an order or a pickup, in both games.
2. A quest card names a person by his name, a type 0x52 to 0x66 by its plain name and others with the level.
3. In the second game a message of any length into the empty list starts the clock anew; in the first, of one line.
4. A raise takes a session hero's body once; the body stays unseen and the hero returns as from any death.
5. In a session each player's kills go to his own counts, and his cards read those.
6. A new kill grade is written to the character file at once, over the counts the file holds.
7. A new spell or a gain of one of the four statistics writes the file at once; experience waits 15 seconds.
8. The names over units are shown at first; Ctrl+K or the Game Options row hides them and the profile keeps it.
9. The key posts the original's line in the second game and does nothing on a campaign map.
10. On a multiplayer map W shows and hides the QUESTS card and Shift+W swaps weapons (`DIV-6348`, `DIV-6349`).

## Code

| kind | its one builder | change |
|---|---|---|
| voice reply | `pkg/game/commandvoice.go` ready | refuses a session map |
| quest card text | `pkg/game/innquestpage.go` questCardText | the unit's name by its kind |
| message list | `pkg/ui/messageline.go` messageList | the restart is a value of the game's row |
| raise of a body | `pkg/sim/controlspirit.go` raiseCorpse | a session hero's body stays |
| kill counts | `pkg/sim/diaryknowledge.go` addDiaryKill | one Diary a player |
| character write | `pkg/game/mapsession.go` writeSession | takes the grades; asked for at once by a changed value |
| game option | `pkg/ui/gameoptions.go` table | one row and its key |
| map screen seams | `pkg/game/missionentry.go` bindSeams | the QUESTS card mode and the message rule |

## Proof

| test | rules |
|---|---|
| `TestMissionPickupKeyUsesTheProfileAndSpeaker` | 1 |
| `TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne` | 2 |
| `TestSessionMapOffersNoSaveOrLoad` | 3, 8, 9, 10 |
| `TestRaisedSessionHeroReturnsAndEachPlayerKeepsHisKills` | 4, 5 |
| `TestSessionWritesKillGradesAtOnce` | 5, 6, 7 |
| `TestUnitLabelSlotsSitOverTheHealthBarOfSmallAndLargeUnits` | 8 |
| `TestGameOptionTableBuildsThePageKeysAndCommit` | 8 |
| `TestSettingKeysPostTheNewStateLine` | 9 |

Release tests at the release: none.

## Open debt

- The counts of a character file do not open the cards of the next map (`DIV-5119`).
- A grade goes to the first number of a look, not to the killed one's (`DIV-7188`).
- A file with the chosen skill 0 or above 5 loads with the first skill (`DIV-7189`).
