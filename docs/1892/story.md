# A mod's new water meets land by a shore and other water by a joint, as the game's water meets land

## Result

A mod's new water, for example a swamp, can now name the land it meets and the water it meets, the game's
water or another new water of the same mod, and ship both edges in the game's own water layout. The map
editor's brush then paints a shore toward land and a joint toward the other water, as it paints the game's
lake shore, and later strokes and random terrain keep the seams closed. Every shore and joint cell is water
to units, as the game's water is. A water ground that names neither is painted in whole squares as before.

## Authority

- Owner: «Да, обе», accepting «если будем добавлять новую воду, то хотелось бы чтобы мы могли настроить стык
  с землей и стык с водой» (for example a swamp).
- `TERR-243`, `TERR-252` (High / Medium): the fixer's corner states, pair table and base class.
- `TERR-PASS-049` (High / Medium): the block plane's water arm is taken on the raw water range, every word
  of groups 8 to 11, shore words included.
- `TERR-PASS-050` (High / Medium): a water word returns the water class and the entry cost 8 ahead of any
  pair or blend level; the rule a mod water group's shore and joint cells follow.
- DIV-4413: updated; a water row's shore and joint cells keep the water kind. DIV-4412, DIV-3199: kept.

## Rules

1. When a water row names a secondary, the brush paints its shore toward that land in the game's water layout.
2. When a water row names a water and its strips' row, the brush paints the joint toward that water.
3. Every terrain stroke and Random terrain read and rewrite shore and joint cells by the one corner rule.
4. Every shore and joint cell blocks and costs as a cell of the game's water groups.
5. A row without the new fields, and every install stroke, write the same bytes as before.
6. The check and the launch refuse a malformed water row and a strip short of the water layout, naming mod and file.
7. The saved map keeps words and group mask; no map or save field is added.

## Code

| kind | its one builder | change |
|---|---|---|
| terrain corner rule | `pkg/mapedit/corner.go` `cornerRule` (`newCornerRule`, `wordQuad`, `pureWords`) | a strip may sit in the water layout; a joint's primary is its water group's class |
| corner rule input | `pkg/mapedit/groupbrush.go` `GroupBlend`, `ruleOf` | `Water`, `Of`; a joint must join a water group's shore to water |
| terrain brush | `pkg/mapedit/brush.go` `tileStroke`; `pkg/mapedit/fill.go` `Variants`, `FillWord` | full cells from the rule; a group brush's variant reads its class |
| Random terrain | `pkg/mapedit/wholemap.go` `lookalikes` | the layout from the word's family |
| mod terrain row reader | `pkg/mod/terrain.go` `ParseTerrain`, `writeTerrain`; `pkg/game/modterrain.go` `modTerrain` | `water`, `water_strips`; water layout frames |
| editor stroke wiring | `pkg/game/modterrain.go` `groupBlends` | shore and joint blends from the rows |
| terrain cost/passability lookup | `pkg/mapload/passability.go` `classifyCosts`, `rawWater` | unchanged: a water row's cell is water |
| water ambient | `pkg/render/terrain/water.go` `IsWaterGroup`; `pkg/ui/ambient.go` `ambientSnapshot` | unchanged: no rule a mod group can join as data |

## Proof

| test | rules |
|---|---|
| `TestModWaterGroupPaintsShoreAndJoints` (new) | 1, 2, 3, 5 |
| `TestModWaterGroupMeetsLandAndWater` (new) | 1, 2, 4, 6, 7 |
| `TestTerrainRowsReadAndRefuse` (extended) | 6 |
| `TestModGroupCellsTakeTheirRowsLandKind` (extended) | 4 |
| `TestBlendedModGroupChecksAndPaints` (extended), `TestBlendedModGroupPaintsByTheCornerRule` | 5, 7 |

Release tests at the release: `TestReleaseMapEditorStrokesLeaveNoSeam`,
`TestReleaseMapEditorThreeClassJunctionsLeaveNoSeam`, `TestReleaseMapEditorBrushFrames` (`pkg/game`), on EN and
RU: the install's strokes run through the changed word reading.

## Open debt

- Where the land, the other water and the group meet, the rule's junction puts land along the stroke's edge, as
  for Cracked, Stones and Land; a joint shows only where the group lies inside that water.
- A mod water group is drawn unanimated and starts no river sound: both key on groups 8 to 11 (DIV-4413 Revisit).
- The editor's terrain page sets neither water field; the joint's row is listed and paints whole cells.
- No release test plays a mod with a water group on an install.
