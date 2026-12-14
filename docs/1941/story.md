# A mod declares document registers: named folders whose entries triggers add

## Result

A mod declares document registers, each a named folder with its entries, texts or pictures.
A trigger gives a register's folder to a character and adds entries to a register; a repeated gift
or add changes nothing. Using the folder opens the documents panel on that register's entries.
Closing the panel tells the map's triggers that the register was opened and which entries the player
reached. The folder is an item: it is dropped, lies on the ground and is picked up.

## Authority

- Owner: «Documents folders», `pipeline/OWNER-RULINGS.md`: one folder per register, entries are its
  options, two operations, two events on close, SAVX for a mod register's state.

## Rules

1. `data/documents.toml` declares `[[register]]` (id, name, icon) and `[[entry]]` (register, id, text or picture).
2. Each register adds one folder item, named by the register, with its icon or the stock documents icon.
3. Give folder puts the folder in a unit's bag unless it lies anywhere in the world already.
4. Add entry reaches the register wherever its folder is; an entry it holds changes nothing.
5. Using a folder opens the one documents panel on its register's held entries, in the register's order.
6. The panel's close counts one open of the register and marks each entry whose page the player reached.
7. Register opened reads the count of closes; entry read reads 1 once the entry was reached.
8. The registers cross the World's byte form; the stock documents open and save as before.
9. A row's `adjust` `documents` gives a folder ("R") into a character's pack and an entry ("R.E") at a fresh start.
10. A won mission gives its registers' state to the town; the next mission and the town save keep the held entries, while the opens and the entries read count per mission and start empty at each seat (owner, board q-documents-carry); a mission save keeps its counts.
11. A save holding a folder or a register's state is SAVX; a mission save's script program keeps the live registers.
12. The mod window's Documents page writes the file: registers, icons, entries, and the places that give each.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `pkg/mod/kinds.go` dataKinds | documents row, `pkg/mod/documents.go` reader and writer |
| mod window page | `pkg/game/mapinspectionworkspace.go` rowsPage | `mapeditormoddocuments.go` |
| mission start adjustments | `pkg/mod/adjust.go` parseAdjust, `characteradjust.go` | `documents` key |
| item and its name and icon | `pkg/game/moditemlayer.go` setModItems | a folder is a treasure row of price 0 |
| trigger operations and events | `pkg/scriptprofile/ops.go`, `extendedops.go` | four row builders in both games' tables with wizard readings, one extended-op row |
| documents screen | `pkg/ui/cover.go` coverRows, `DocumentSource` | register as data; `RegisterSource` |
| World form and save | `pkg/sim/formwrapper.go` formWrappers, `pkg/game/modmark.go` mark | `DOC1` wrapper v154; mark `documents`, script program `Registers`: SAVX |
| mission seat and campaign store | `pkg/game/worldcarriers.go` carriers | the mod's registers; town points in `modregisters.go`, as the globals |

## Proof

| test | rules |
|---|---|
| `TestModDocumentRegistersRound` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestModDocumentRegistersSaveAndLoad` | 10, 11 |
| existing adjust, Missions page and mod page tests | 9, 12 |
| `TestEveryDataKindIsDeclaredWhole`, `TestModsDocListsTheDeclaredKinds` | 1 |
| existing documents panel and form tests | 8 |

Release tests at the release: `TestReleaseDocuments1176ActualGrantsReturnShopColdSave`,
`TestReleaseDocPayloadMissionSAVRoundTrip`, `TestReleaseModItemShopEquipSaveAndLoad`,
`TestReleaseUnmoddedTownSaveHasNoModLeaf`.

## Open debt

- No test drives the Documents page or the `adjust` `documents` key.
- The trigger wizard takes a register and an entry by number, not by a choice of names.
