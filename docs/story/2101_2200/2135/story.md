# A town save of the second game is whole by itself

## Result

A game saved in a town of the second game now opens from its own records.
Small additions in the file keep what the records have no place for.
The save goes on the same when the older second copy inside it is damaged or gone.
The kill count no longer falls to zero, and a hero no longer carries his bag's weight twice into a mission.
Saves made in a mission, and all saves of the first game, are as before.

## Authority

- The owner requires the second game's own records to carry the game, without the copy in the first game's form.
- R2-ENGINE-614, R2-ENGINE-1402 and R2-SESSION-660: the original reads named keys only, so our leaves do not disturb it.
- R2-SESSION-285 and R2-ENGINE-5401: its SAVE writes its own keys only, so a file it saved again has no leaf of ours.
- R2-SESSION-664: the file holds no random state.
- R2-ENGINE-048 and R2-SESSION-052 place the finished missions, R2-ENGINE-323 and R2-ENGINE-772 the kill count.
- DIV-4887 keeps shortcut items in the Againrom records of the save.

## Rules

1. When a town is saved, the file holds the session leaf, and a row for each value that its records do not give back.
2. When a town file has the session leaf and every leaf reads, LOAD reads records and leaves and not the copy.
3. When it has no session leaf, LOAD reads the copy; without a copy it reads the records alone.
4. When a leaf does not read, LOAD reads the copy, and the copy decides or refuses as before this story.
5. When a leaf does not read and there is no copy, its fields come from the records, with a line on stderr.
6. When it is the mod mark that does not read and there is no copy, LOAD refuses the file.
7. When a loaded town is saved again, its leaves are the same.
8. A mission file has no session leaf, and its bytes stay as they were before this story.

## Code

| kind | its one builder | change |
|---|---|---|
| choice of what LOAD reads | `pkg/formats/sav/supplement_leaf.go` LoadDocument | new; every LOAD asks it; one decode of the file |
| leaves of the engine | `pkg/formats/sav/supplement_leaf.go` supplementLeaves | same table; a town store drops a leaf that does not read |
| rows of a town | `pkg/game/townleaves.go` townFile | new; compares with the town that a LOAD of the file gives |
| town LOAD | `pkg/game/originalrestore.go` restoreOriginalTown | takes the rows; the hero's sex comes from his record |
| bag and load | `pkg/game/partyitemhome.go` takeBagLoad | takes the bag's weight off the hero |
| background save | `pkg/game/autosavequeue.go` detachedExporter | its comment names what the town's LOAD reads |

## Proof

| test | rules |
|---|---|
| `TestReleaseSecondTownSaveIsWholeWithoutItsCopy` | 1, 2, 7 |
| `TestSecondTownSaveWritesTheSecondGameRecords` | 1 |
| `TestTownLeavesByForm` | 2, 3, 4, 5, 6 |
| `TestSecondMissionSavePointsWriteTheSecondGameFile` | 8 |

Release tests at the release: `TestReleaseSecondTownSaveIsWholeWithoutItsCopy`.
The comparison of 172 files, the table of fields and the times are in the review folder of this story.

## Open debt

- A mission is still loaded by its copy. Its leaves are the second half: the kind of unit first, then groups and clocks.
- The copy is still written in towns; it can go when no reader needs it. `pkg/game/exceedssav.go` still reads it.
- If the rows of a town cannot be built, SAVE writes the copy alone and says so. No such town is known or tested.
- 21 files cannot be saved again and are not counted, among them 097, 185, 212 and 260 (an open notice of a won game).
