# A map editor client resizes the open map in either game

## Result

A map editor client gives the open map new sides with one call, in either game. The old ground stays at a chosen
edge, corner or the centre, every old cell with its tile, height and object, and every record, trap, script cell,
area and music area moves with it. New cells are grass at height 64 with no object. A record that would land off the
map, or where add_record refuses its kind, refuses the call, named; crop removes them, a trap alone, and lists every
record it removed. A dry call changes nothing, and Undo takes a resize back in one step.

## Authority

- Owner: the story brief, «one size builder for both games, plus resize_map over MCP».
- ALM-WRITER-099: the header data size word is 4 x width x height + 72; the loader does not read it.
- TERR-PASS-049: the terrain planes have a row stride of 256, which bounds a side at 256, and the ingest stamps an
  8-cell border on every edge.
- The lower bound 8 is Againrom's own (`alm.MinSide`, shared with `OriginalTerrainPlanes`): the smallest side the
  8-cell border stamp fits. No claim states a loader lower bound; the original editor offers 32..256
  (ALM-NEWMAP-237). On sides 8..16 every cell is ring, so such a map holds no unit, structure or drop zone.
- ALM-NEWMAP-237, TERR-246: a new map is grass (tile word 0x11) at height 64.
- R2-ASSET-084: the second game's type-12 record is a head, then music areas whose first words are x and y.
- TERR-PLACE-208, R2-ENGINE-2094, R2-ASSET-259: the ring and band cells the admission table refuses.

## Rules

1. A resize gives the map its new sides in both games; old cells and every record cell move by the anchor's offset.
2. A new cell holds tile 0x11, height 64 and no object; an old cell keeps its height and object, band included.
3. A record or script cell landing off the map or where the add row refuses its kind refuses the call, named.
4. Crop removes each as delete_record or delete_drop_zone does, a trap alone, and lists every record removed.
5. A side outside 8..256 is refused naming the bounds.
6. A dry call lists what moves, goes or falls outside and changes nothing.
7. One resize is one undo step.

## Code

| kind | its one builder | change |
|---|---|---|
| map size, cell shift | `pkg/mapedit/resize.go:94` Resize, `:412` sizeEdit, `:368` cellFields | new: one size builder; formats differ by row |
| map writer, bounds | `pkg/formats/alm/newmap.go:33` DataSize, `:27` MinSide, MaxSide | shared by NewMap, `OriginalTerrainPlanes` and Resize |
| record walk | `pkg/mapedit/section.go:252` walkRow, `:495` Move | music area row `pkg/mapedit/second.go:69` |
| cell admission | `pkg/game/mapcelladmission.go:57`, `:84` the table's add rows | read by resizeAdmits (`:191`), passed to Resize as Admits |
| plane paste | `pkg/mapedit/patch.go:62` pastePatch | bands as data: PastePatch passes the format's, unchanged; Resize passes none |
| command, undo | `pkg/ui/mapeditorcommands.go:332` resize_map; `pkg/mapedit/editor.go:194` Squash | one command table row; the host's change |
| crop removal | `pkg/game/mapinspectionterrain.go:72` resizeRemove | deleteRecord; a trap by deleteObject; deleteDropZone |
| removal naming | `pkg/mapedit/resize.go:251` keyedItems | the record keys of `pkg/mapedit/recordkey.go:45` |

A search for writers of the sides word and the data size word finds NewMap, which builds a whole new file, and
sizeEdit, the one edit of an open map; there is no second size builder. `pkg/mapedit` holds no cell rule of its own:
the resize judges a cell by the grid and by Admits.

## Proof

| test | rules |
|---|---|
| `TestResizeGrowsWithEachAnchorAndMovesEveryCell` | 1, 2, 7 |
| `TestResizeKeepsEveryOldCellInTheBand` | 2 |
| `TestResizeShrinkRefusesNamingWhatFallsOutsideAndCropRemovesIt` | 3, 4, 7 |
| `TestResizeAdmitsRefusalFallsOutside` | 3, 4 |
| `TestResizeCropNamesEveryRecordItRemoves` | 4, 7 |
| `TestResizeRefusesASideTheGameDoesNotTake` | 5 |
| `TestResizeMapCommandIsOneUndoStep` | 3, 4, 5, 6, 7 |
| `TestResizeMapRefusesWhatTheAddRefusesOnTheNewRing` | 3, 4 |
| `TestResizeMapRefusesASecondGameStructureAtTheNewEdge` | 3, 4 |
| `TestResizeAdmitsASackAsTheAddDoes` | 3 |
| `TestResizeMapCropKeepsTheInsideTrapsOfATrapSet` | 4 |

Release tests at the release: none.

## Open debt

- No window route: a menu entry needs a prompt for width, height and anchor, which the table does not give.
- Crop refuses a script node a trigger still names, other than a drop zone, as delete_record does.
- A structure's footprint is not judged against the new edge, only its own cell.
