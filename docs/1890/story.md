# A mod's terrain fades into the game's land at its edges, as the game's grass does

## Result

A mod's new ground can now name the game's ground it fades into, for example land, and ship its pictures in the
game's own blend layout. The map editor's brush then paints edges, corners and tips around it and puts land
between it and any other ground, as it does for grass, and later strokes and random terrain keep the seams
closed. Units walk the faded edge cells as they walk the same edge of the game's own grounds. A ground that
names nothing is painted in whole squares as before.

## Authority

- Owner: «Да, историей», on «Дать земле мода подложку, например secondary = "land" в data/terrain.toml, и полосы
  в раскладке игры: 4 колонки × 14 кадров с краями, углами и кончиками».
- `TERR-243`, `TERR-252` (High / Medium): the fixer's corner states, pair table and base class.
- `TERR-PASS-050` (High / Medium): a strip group's cell takes its pair's secondary at blend level 1..2 and the
  primary at 3..5, with the cost blended in five steps; the rule a blending mod group's cell follows.
- `MISSION-083` (High): the minimap colours a cell from its word's own entry in a 52x14 picture, which holds no
  entry for a mod group; so the group's row colour decides every cell.
- DIV-4413: updated; a row with a secondary blends by `TERR-PASS-050`. DIV-4412: words and mask kept.

## Rules

1. When a row names a secondary kind, the brush paints transitions into it and puts it between the group and others.
2. Every terrain stroke and Random terrain read and rewrite a blending group's cells by the install's corner rule.
3. A row without a secondary is painted in whole cells, and install strokes write the same bytes as before.
4. A blending group's cell takes the class, cost and block an install strip's cell of that frame takes.
5. The minimap draws every cell of a mod group in the row's colour.
6. The check and the launch refuse an unknown or water secondary, a water row with one, and a short strip.
7. The saved map keeps words and group mask; no map or save field is added.
8. The editor's terrain page sets the secondary and refuses a ground without the layout or walking as water.
9. On a second-game map the same rule paints, and Random terrain draws a blending group's cells inside the band.

## Code

| kind | its one builder | change |
|---|---|---|
| terrain corner rule | `pkg/mapedit/corner.go` `cornerRule` (`wordQuad`, `TileFix`) | strips and steps become a value; a blend adds its strip |
| terrain brush | `pkg/mapedit/brush.go` `tileStroke` | a group brush with `Blends` paints `GroupClass` through `TileFix` |
| Random terrain | `pkg/mapedit/wholemap.go` `RandomizeTerrain` | takes the blends; `cornerRule.lookalikes` |
| mod terrain row reader | `pkg/mod/terrain.go` `ParseTerrain`, `writeTerrain` | `secondary`; strip frames in `modTerrain` |
| terrain cost/passability lookup | `pkg/mapload/passability.go` `classifyCosts` | pair (kind, secondary) through the blend levels |
| editor stroke wiring | `pkg/game/mapinspectionbrush.go` `paintStroke` | `groupBlends` of the table on every terrain stroke |
| editor terrain page | `pkg/game/mapeditormodterrain.go` `terrainPage`, `terrainDraft` | Blends into field |
| minimap colour | `pkg/game/modterrain.go` `minimapGroupColours` | unchanged |

## Proof

| test | rules |
|---|---|
| `TestBlendedModGroupPaintsByTheCornerRule` (new) | 1, 2, 3, 9 |
| `TestBlendedModGroupChecksAndPaints` (new) | 1, 6, 7 |
| `TestModGroupBrushPaintsWholeCellsAndSaves`, `TestRandomTerrainKeepsModGroupCells` | 3, 7 |
| `TestModGroupCellsTakeTheirRowsLandKind` (extended) | 4 |
| `TestModGroupColoursReachAViewerWithNoPaintData` | 5 |
| `TestTerrainRowsReadAndRefuse` (extended) | 6 |
| `TestTerrainPageAddsAGroundFromOnePicture` (extended) | 8 |
| `TestHostWholeMapCommandsFollowTheSeed` | 2 |

Release tests at the release: `TestReleaseMapEditorStrokesLeaveNoSeam`,
`TestReleaseMapEditorThreeClassJunctionsLeaveNoSeam`, `TestReleaseMapEditorBrushFrames` (`pkg/game`), on EN and
RU: the install's strokes run through the rule value.

## Open debt

- No release test plays a mod with a blending group on an install.
- A blending group's frames outside the layout (column 0 and 3 frames 6..13, columns 1 and 2 frame 13) take
  no corners.
