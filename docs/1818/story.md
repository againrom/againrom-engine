# A second-game map gets random terrain, unit overrides, an Objects list and a test play that names its party

## Result

On a second-game map Ctrl+E now redraws the terrain among tiles of the same class, and a unit's override
section lists its health and maximum health, the two record fields the game reads. The Objects palette lists the
plain building kinds, the item "for" line says the class limit belongs to the item's data row, and test play
says that the map declares no party. Spell sets, which the game does not have, stay off.

## Authority

- Owner: «Делай паритет»: the second game's editor matches the first game's; its shape is the whole.
- Owner: «Как рекомендуешь»: no campaign refusal in second-game test play, no hero choice in its mission table.
- `R2-ENGINE-2150` (High / Medium): classes per tile word, class 8 and groups 8 to 11 close the cell.
- `R2-ENGINE-1665` (High): the classifier tables and the blend weights.
- `R2-ENGINE-2153` (High / Medium): a type-6 record replaces health and maximum health only.
- `R2-ENGINE-2154` (High / Medium): each caster element binds alone; no set.
- `R2-ENGINE-2156` (High / Medium): a kind with no loader, client map-build or state-15 branch is plain (Medium).
- `R2-ENGINE-2155` (High / Medium): the class limit is parameter 15 of the item's data row.
- `R2-ENGINE-2157` (High / Medium): a one-map start builds owners without a hero; the party list writer is Unknown.
- `DIV-5538`: the fill keeps class, blend and closing state, and leaves the edge ring.

## Rules

1. When random terrain runs on a second-game map, no cell inside the band changes class, closing state or byte.
2. When random terrain runs on a second-game map, the edge ring, a mod group and a tile with no class keep their words.
3. When a second-game unit's override section opens, it lists health and maximum health, each shown at -1 as none.
4. When health or maximum health is written on a second-game unit, the map saves it and reads it back.
5. When the Objects palette is built for a second-game map, plain kinds list there, a kind with a state-15 arm not.
6. When a second-game item row is edited, the "for" line names the item's data row and writes no map byte.
7. When test play starts on a second-game map, no party window opens and the line names the party as Unknown.
8. When the map is a first-game map, its terrain fill, overrides, Objects kind, suits and test play line are as before.

## Code

| kind | its one builder | change |
|---|---|---|
| editor row of a format | `editRows` in `pkg/game/mapeditrow.go` | `overrides` and `testNote`, no terrain refusal |
| terrain brush and random fill | `RandomizeTerrain` in `pkg/mapedit/wholemap.go` | tile classifier as row data |
| unit override rows | `overrideLines` in `pkg/game/mapinspectionoverrides.go` | keys and absent value by row |
| record link step (spell sets) | `spellSets` of the row | unchanged, no claim admits sets |
| editor tables | `editorTables` in `pkg/game/mapeditortables.go` | plain kinds, the suits word |
| test play | `testPlayWith` in `pkg/game/mapedittestplay.go` | the row's note joins the line |

## Proof

| test | rules |
|---|---|
| `TestSecondMapRandomTerrainKeepsTheClass` | 1, 2 |
| `TestSecondMapRandomTerrainRuns` | 1 |
| `TestSecondUnitOverridesAreHealthAndMaximumHealth` | 3, 4 |
| `TestSecondObjectKindsAreThePlainBuildings` | 5, 8 |
| `TestSecondItemSuitsBelongToTheDataRow` | 6, 8 |
| `TestSecondTestPlayLineNamesTheUnknownParty` | 7, 8 |
| `TestFirstGameEditorRowsKeepTheirContent` | 8 |

Release tests at the release: `TestReleaseEditorTablesFollowTheInstall`.

## Open debt

- Spell sets and a move with the building wait for a claim that a set or a move is read by the game or the editor.
- The tile classes of groups 13 to 15, and whether a tile is read beyond class and byte, are Unknown.
- The Objects list rests on the loader's bodies read; hover, panel and renderer readers of a kind are not read.
- The party list writer behind the drop list is Unknown, so no second-game party window opens.
