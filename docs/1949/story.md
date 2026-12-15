# The second game's character list keeps the files that belong to it

## Result

The second game's character list now leaves out a character file that belongs to another server, as the
original's list does, and says on its message line how many files it left out. Every character file the
original and the engine write is still listed. The second game's saved Hall pairs, hotkey cells and Scenario
record, and its kill counts, already came back as the file held them; this story keeps them so and records
what the original's reader does that the engine's does not.

## Authority

- Owner: «открытых вопросов по второй игре, который нас отдаляет от фиделити»: one batch of answers per research
  landing.
- Claims: R2-SESSION-778 and R2-ENGINE-1840 for the owner key; R2-ENGINE-4200 and R2-SESSION-779 for the tail;
  R2-ENGINE-1269 and R2-ENGINE-1272 for the kill count.
- DIV-4990: the owner kept one count for look-alike creatures, so the fold stays. DIV-2736: the owner's seed
  and stream restore on LOAD, so the original's clock reseed is not built.

## Rules

1. When the second game's list reads a file, it lists it only when its owner key is 0 or one of the two filled values.
2. When a file is left out for its owner key, the message line counts it with the unreadable files.
3. When a second-game file is read, the tail's pair list, Hall words, Scenario record and nine cells are its own.
4. When a second-game kill count reaches 14 it stops, and the card grade is 7.

## Code

| kind | its one builder | change |
|---|---|---|
| character list filter | `characterStoreRow.name` in `pkg/game/characterstore.go` | the second game's row checks the owner key |
| second-game file tail | `SecondTail` in `pkg/formats/sav/secondtail.go` | none: found built |
| kill count | `diaryCap` in `pkg/sim/gameprofile.go` | none: found built |

## Proof

| test | rules |
|---|---|
| `TestListedUnderKeepsTheOwnerKeyAndTheTwoFilledValues` | 1 |
| `TestCharacterStoreListsEachGamesFolder` | 1, 2 |
| `TestSecondTailReadsEachPartToTheEnd` | 3 |
| `TestSecondGameKillCountCapsAtFourteenAndGradesSeven` | 4 |

Release tests at the release: `TestReleaseCharacterStoreDecodesTheInstalledCharacterFiles`.

## Open debt

- DIV-6382, DIV-6383: the marker pair and a scalar Selection that the original reads and the engine refuses.
- DIV-6385, DIV-6386: the lock file and the file size bound; the original's clear and buffer are unread.
- DIV-5192, DIV-5247, DIV-4306: the real server key, bit 0 of the join, the cells after New Game.
