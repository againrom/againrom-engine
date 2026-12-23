# A started mission holds what a loaded one holds

## Result

A mission just started now holds its session timer, the kill journals of the player and of each full hero, and the
ground values under every cell that holds something,
as a mission loaded from a save of the original does. A save writes them from the mission, and a load keeps them.
Before, a save wrote constructed values, marked them absent, and a load threw them away again.
Play looks the same.

## Authority

- `SAV-SESS-031`, `SAV-1868`, `SAV-1079`: the session head is a timer with frequency 10,000,000 and divisor 10,000.
- `SAV-667`, `SAV-846`: a new Diary has one untouched element per Units row; a Player is made with one.
- `SAV-846`, `SAV-1785`: a Human gets one only from the arm that makes a player character; a hired Human has none.
- `R2-ENGINE-208`: the second game's Human holds no Diary.
- `R2-ENGINE-760`: the second game's timer has the same divisor rule.
- `SAV-CELLENTRY-582`: a new cell entry keeps the cost and the static byte its cell had.
- `DIV-2885`: the difference this story narrows. `SAV-1371`: a LOAD may leave runtime ids marked that nothing carries.

## Rules

1. When a mission starts, its World holds the session timer and the local Player's Diary.
2. When a mission starts in the first game, each Human with a player character's type word has a Diary of his own.
3. When a Human is hired, or belongs to the second game, he has no Diary, also after a SAVE and a LOAD.
4. When a map has buildings, every cell entry has a baseline row from the start, also a cell without a building.
5. When a mission is saved, these come from the World alone and none is marked absent.
6. When a save is loaded, they are bound as an original's.
7. When an older engine save marks an untouched Diary of a Human who takes none, LOAD drops it.
8. When a file holds an all-zero timer, LOAD makes the timer with the routine a mission start uses.
9. When a mission goes on and its save is loaded, both stay equal, also after a second save.

## Code

| kind | its one builder | change |
|---|---|---|
| session head | `pkg/sim/originalsession.go` ConstructSessionHead | start, LOAD and the second game's timer use it |
| Diary | `pkg/sim/diaryknowledge.go` constructDiary | start and join use it for whom TakesDiary names; a kill no longer makes one |
| baseline row of a cell entry | `pkg/sim/savedcellplanes.go` syncSavedStructureCell | also for entries older than the roster |
| carrier table | `pkg/game/worldcarriers.go` | the rows that dropped the three carriers are gone |

## Proof

| test | rules |
|---|---|
| `TestReleaseStartedMissionAndItsSaveAreOneState` | 1, 2, 3, 4, 5, 6, 7, 9 |
| `TestReleaseMissionStartHoldsTheSessionTimer` | 1, 8 |
| `TestMilestone2WriterCarrierInstruments` | 5, 6 |
| `TestCurrentGroupsKeepAbsentPlayerAndFormationCarriers` | 5, 6 |

Release tests at the release: the first two rows.

## Open debt

- `DIV-2885` stays open: cell records and zero cell tails, and the archive identity of actors, items and Sacks.
- A World without cell planes, which no installed game makes, takes the file's rows for cells that had none.
- The second game is built from its claims and was not played here; rule 3 is proved in the first game only.
- No test covers a character who joins in play, nor a town that gets no knowledge from an empty Diary.
