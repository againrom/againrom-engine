# A mission begun by our game goes on from the records of its save

## Result

A mission of the second game that you begin and save now opens from the records of the original's form.
The second copy of the mission inside the file is no longer needed for it, whole or damaged.
Buildings, walls of fire, ghosts, blessings and the marks of the map's script come back as they were.
Older saves and saves of the original open as before.

## Authority

- Owner: the second game keeps its state once; all ways to open a save work, and the copy goes last.
- DIV-7433: a mission file states which of its units and what of its order are the engine's own.
- DIV-7969: a LOAD by the records gives the things of a mission no number.
- DIV-7020: a number above its field in the records keeps the copy first.

## Rules

1. A mission begun with cell planes is saved with the leaf that makes LOAD read the records, not the copy.
2. LOAD gives its buildings, cell slots, Groups and script marks as the start of the map and the play made them.
3. A standing wall of fire closes its cells after LOAD.
4. SAVE, LOAD, SAVE, LOAD reads the records each time and gives the same mission.
5. A file of an older build, without the new rows, is read by its copy, and by the records where the copy is damaged.
6. An old blessing, a stand-down and the owner of a shot in flight come back without the copy.
7. SAVE keeps the copy first by itself for a mission the rows do not state, never by the number of a mission.
8. The records are the ones an original reads, unchanged.
9. After LOAD a body does not fall once more and keeps its look; casts, strikes, steps and the sounds that wait go on.
10. A trigger a script put on a cell in play stands in the record of the cell after LOAD.
11. A LOAD without a mod of the save takes its spells, units and things out of the rows as out of the copy.
12. A member of the party who fell or serves another Player keeps his place and his number, with a body or without.
13. Each unit keeps its number, and a new one takes none that was used.
14. A party whose members are all dead opens with them, and no new hero enters. The script names them as before.
15. The cells in sight and the explored cells are those of the moment of SAVE.
16. A living member whose record the tables do not know stays in the party.
17. A unit that stands keeps its last step, and a unit made in play stays one.
18. A unit whose maximum of health is below 0 loads by the records, with a maximum of 0.

## Code

| kind | its one builder | change |
|---|---|---|
| Form of a World | `pkg/sim/nativeform.go` NativeForm | `Planes`: a mission begun with cell planes. |
| Rows of a mission | `pkg/game/missionleaves.go` writeMissionRows | `Listed`, `Names`, `Slotless`, `Events`, `Screen`. |
| What the driver shows | `pkg/game/residuecarrier.go` residueCarriers | `byUnits`; `Strike` of the attack clocks; `Sight`. |
| Members and numbers | `pkg/game/missionmembers.go` stateApart, seatOwn, `missionnumbers.go` | `Apart`, `Numbers`. |
| Last step | `pkg/sim/missionstep.go` LastStep | `Steps`. |
| Unit made in play | `pkg/sim/missionrecords.go` restoreMissionWords | `Words.Generated`. |
| Choice at SAVE | `pkg/game/missionrecordrows.go` begunHere | Two cases are left. |
| World carrier | `pkg/game/worldcarriers.go` worldCarrierSet | One row: names of records left out of the script. |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionFileKeepsTheKindOfItsUnits` | 1, 2, 4, 5, 6, 7, 8, 9 |
| `TestAMissionBegunWithPlanesTakesItsFormBack` | 2, 3, 7, 10 |
| `TestASaveKeepsWhatAnOffModHolds` | 11 |
| `TestMissionCellWithoutARecordStaysWithoutOne` | 2 |
| `TestAMissionFileKeepsTheMembersWhoFell` | 2, 9, 12, 13, 14, 15 |
| `TestALivingMemberNoTableKnowsStaysInTheParty` | 16 |
| `TestAUnitOfANegativeMaximumLoadsByItsRecords` | 18 |
| `TestTheRowsKeepTheCellsInSight` | 15 |
| `TestTheRowsNameAMemberOfAnotherPlayer` | 12, 13 |
| `TestAStandingUnitTakesHisLastStepBack` | 17 |
| `TestTheNumbersOfStandingUnitsAreKept` | 13 |
| `TestAUnitMadeInPlayIsOneAfterLoad` | 17 |

Release tests at the release: none.

## Open debt

- The copy stays in the file until its removal is decided. Files with a mod mark, with a number above its
  field and of older builds need it.
- A standing wall of fire cast by our unit in a loaded mission of the original does not close its cells after LOAD.
