# A second-game map is made new, carries its texts and blocks cells by one brush

## Result

A map maker can now start a new second-game map at the size they choose and save it as a second-game map.
«Тексты внутри» now stores the text pages inside an extended second-game map.
The object brush of a second-game map paints one value named Blocking and clears it; no raw number is shown.
A blocked cell reads Blocking and can be moved and deleted.

## Authority

- Owner: «a new second-game map has the size the author chooses and holds at least the type 1 and type 2 records».
- Owner: «Тексты внутри» writes the extension record into a second-game map.
- Owner: one brush named «блокировка»; no raw number 1..209 is shown or chosen.
- `R2-ENGINE-2292`: with no type-0 record the loader keeps 16 by 16 cells, dwords 0x84 and 0x88 at 1.
- `R2-ENGINE-2290`: the second game's map loaders pass over a record of a type above 12.
- `R2-ENGINE-2291`: no reader tells one nonzero type-3 byte from another; each blocks the cell.
- `DIV-5750` new second-game map; `DIV-5751` texts record of a second-game map; `DIV-5752` blocking byte 1.

## Rules

1. When the editor makes a new map on the second game, the map is a second-game map of the chosen size.
2. A new second-game map saves, opens again as a second-game map and is single-player; multiplayer is refused.
3. When «Тексты внутри» is on for an extended second-game map, its save holds the pages.
4. The second-game object brush lists clearing and Blocking only, with no number and no picture.
5. A type-3 cell reads Blocking with one detail line, moves with its own byte and deletes to 0.
6. A paste or area move on a second-game map carries each object byte as it stands, outside the edge ring.
7. In the edge ring a type-3 move from or onto a cell, and a delete, is refused with the brush's ring line.

## Code

| kind | its one builder | change |
|---|---|---|
| new map | `alm.NewMap` over `newMapForms` | second-game form added as data; `NewMapSpec.Format` picks it |
| new map in the editor | `newAuthorMap` with `gameFiles.newMapFormat` | format from the game's files row; mode and start read the edit row |
| editor seams | `editRows` in `pkg/game/mapeditrow.go` | second row offers the texts switch; moves and deletes scenery |
| texts record | `alm.AppendTextsRecord` with `againromRecords` | second format takes record 101; record walk in the map's format |
| plane brush rule | `formatRows` planes in `pkg/mapedit/second.go` | object values 0 and 1 |
| object brush rows | `BrushObjects` in `pkg/game/mapinspectionbrush.go` | a row with values lists them by the row's scenery word |
| scenery record text | scenery projection in `pkg/game/mapinspection.go` | a row's scenery word names every nonzero byte |
| paste | `PastePatch` in `pkg/mapedit/patch.go` | object bytes copied as they stand |

## Proof

| test | rules |
|---|---|
| `TestSecondMapNewMapOfAChosenSizeSavesAndLoads` | 1, 2 |
| `TestSecondMapTextsInsideWritesAndReadsBackTheTextsRecord` | 3 |
| `TestSecondMapBlockingBrushAndRecord` | 4, 5 |
| `TestSecondMapPasteKeepsTheEdgeRingAndCarriesObjects` | 6 |
| `TestSecondMapBlockingRefusesTheEdgeRing` | 7 |

Release tests at the release: `TestReleaseSecondMapViewsDrawOnlyWhatIsDecoded`,
`TestReleaseSecondMapTerrainEditSavesAndReloads`,
`TestReleaseSecondMapPalettesListTheCatalogAndNameEveryPlacement`.

## Open debt

- Sizes, tile and height of a new second-game map are the first game's until a read of the original's new-map command.
