# The terrain brush picks a tile by click, limits the random fill and can paint only water

## Result

The map editor's Terrain window shows the chosen ground's look-alike tiles in two rows. A click in the first row
paints with that tile and shows it as the preview; a click in the second marks tiles the random fill draws from,
and with none marked it draws from all as before. A new row switches a stroke to replace only water, the game's
or a mod's, so a ground can be painted inside a lake without touching its shores or the land. The marks and the
switch last while the editor runs and are kept neither in the editor's options nor in the map.

## Authority

- Owner: «можем ли мы выбирать варианты земель кликом в кисти земель? можем ли мы настраивать какие будут
  использоваться для генерации случайно? -- надо добавить» and «можем ли мы сделать такой инструмент для воды,
  чтобы заменить мазком ТОЛЬКО ВОДУ», accepted «Да, обе». Editor direction; no ROM1 behaviour changes.

## Rules

1. When a ground has more than one tile, a click on a tile in the Paint with row makes it the fill and the preview.
2. A click in the Random from row marks or unmarks that tile for this ground alone and turns the fill to Random.
3. A random stroke with marked tiles lays only marked tiles in the centre; none marked draws from all tiles.
4. Under Only water a stroke paints only cells whose ground is water, the game's or a mod ground of the water kind.
5. Under Only water another cell changes only where the corner rule needs it for the painted cells.
6. The paint tool takes the variant, the pool of marked variants and the mask, and refuses a pool or mask out of range.
7. Without marks and with Any ground a stroke writes the same bytes as before.

## Code

| kind | its one builder | change |
|---|---|---|
| brush fill | `pkg/mapedit/fill.go` `Brush.FillWord` | `Fill.Pool`; a blending group's brush reads its class's tiles |
| terrain stroke | `pkg/mapedit/brush.go` `tileStroke`, `groupbrush.go` `groupStroke` | `Brush.Replace`, `KindOf` keep cells unpainted |
| terrain classifier | `pkg/mapload/passability.go` `classifyCosts` | `Table.TileClass` reads it with the table's mod rows |
| editor stroke wiring | `pkg/game/mapinspectionbrush.go` `paintStroke`, `terrainFillBrush` | pool into the fill; `brushMasks` data |
| brush window rows | `pkg/ui/mapeditorbrush.go` `brushWindowOf`, `brushRow` | mask row from the `brushMasks` table |
| brush window grid | `pkg/ui/editorpopup.go` `popupGrid` | `terrainVariantGridSpec`, as the height mode grid |
| brush MCP arguments | `pkg/ui/mapeditorcommands.go` `paint`, `decodePaint` | `pool`, `mask` |

## Proof

| test | rules |
|---|---|
| `TestTerrainVariantGridPicksMarksAndMasks` (new) | 1, 2, 6 |
| `TestOnlyWaterStrokeReplacesOnlyWater` (new) | 4, 5 |
| `TestRandomFillIsFreshPerStrokeAndKeepsEdges` (extended) | 3, 7 |
| `TestBrushWindowFillRowChoosesTheCentreFill`, `TestBrushWindowHasNoFillRowWithoutVariants` (extended) | 1, 7 |
| `TestMapEditorBrushSizeControlsMoveOneSize` (extended), `TestEditorMCPKeyRowsHaveNoTools` | 6, 7 |

Release tests at the release: `TestReleaseMapEditorStrokesLeaveNoSeam`, `TestReleaseMapEditorBrushFrames`
(`pkg/game`), EN and RU: unmasked strokes through the changed stroke.

## Open debt

- No release test paints Only water over an installed lake or shows the tiles grid with installed pictures.
