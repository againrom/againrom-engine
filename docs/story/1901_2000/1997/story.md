# A mod names the second game's install and imports its structures

## Result

A mod's main page records the folder of the other game's install, the second-game key of mod.toml. With it
set, the Structures page offers that game's structure and object classes, and choosing one writes the mod's own row
in data/structures.toml or data/objects.toml and copies its pictures into assets as PNG. The Spells page reads
the same setting. Where the folder does not resolve, the offer is absent and rows already copied keep
working.

## Authority

- Owner: the path to the second game is recorded in the mod; with it set the editor offers the second
  game's structures and objects; placing one writes the mod's own rows and copies its pictures as PNG, so
  the mod stands alone; a modder where the path does not resolve sees nothing break.
- Owner: «А rom2 затем будет таким же способом добавлять.»

## Rules

1. The `second-game` key round-trips through the manifest reader and writer, and a new mod writes no empty key.
2. The Spells and Structures pages read the one stored path; the starter list only fills it in by a main-page action.
3. Choosing a second-game structure or object writes one row and its PNG; a structure keeps its health and ruin.
4. A path that does not resolve to a valid install of the other game shows no offer and breaks nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| mod manifest key | `mod.ManifestKeys` | one more row, `second-game` |
| manifest write | `setManifestField` | the pick action calls it |
| structure row add | `structureRowImport` | extracted from `structureAddImport`, which now calls it |
| object row add | `mod.NewObject` through `editRows` | the import writes the same row a modder writes |
| cell sheet picture | `composeCellSheets` | new, the inverse of `cutCellSheets` |
| second install lookup | `otherGameInstall` | reads the manifest path, not the starter list |

## Proof

| test | rules |
|---|---|
| `TestSecondGameRoundTripsThroughTheManifestWriter` | 1 |
| `TestStructuresPageImportsTheOtherGamesClass` | 2, 3, 4 |

Release tests at the release: none.

## Open debt

- A variable-size class is not imported; a structure imports its base and ruin blocks, not its animation frames.
- An imported object is its first frame only, drawn with the mod object anchor, not the original's.
- No page lists or removes imported object rows.
- The offer is a choice on the Structures page, not a placement on the map.
