# Copy a village between mods

## Result

An assistant can preview a rectangle of one map and copy it straight into another mod.
The preview lists player numbers, what stays behind and what the destination lacks.
Map makers can reassign the players who own buildings and units or appear in triggers.
One undo takes the village, texts and imported portraits back out.

## Authority

- Owner: «Доделывай mcp». The accepted plan calls for a direct region copy with a preview and one undo.

## Rules

1. A copy takes a rectangle and offset between named maps of the same game, open or closed.
2. A preview lists records by kind, local and mixed triggers, missing rows, imports and number changes.
3. A missing dependency must come with the copy or stop it with a reason.
4. One undo on the target restores the map and its texts and imports. The source stays and no extra map appears.
5. The copy works in both games and refuses a mod of the other game.
6. Owners and script players keep their numbers or use the supplied mapping. A missing target player stops the copy.
7. An outside cell in a local trigger, a missing mission task or a map speaker stops the copy by name.
8. The report names omitted traps. Selected traps, teleports and building goods stop the copy.
9. Mixed and cell-only triggers appear once in the omitted list. Their outside cells never block the copy.

## Code

| kind | its one builder | change |
|---|---|---|
| map address | `sourceMapIndex`, `openMapEntry` | Read a mod map by key or path and reuse an open tab. |
| rectangle | `commandCopyBetweenMaps`, `Patch.Contains` | Use the same clip and test cells against its bounds. |
| map numbers | `Document.NumbersIn` | Limit the existing number scan to the selected records and cells. |
| references | `copyParameters`, `regionPlan.refs` | Check and rewrite record owners, script slots and dialogue references. |
| groups and variables | `pasteGroups`, `variableNumbers.fresh` | Report fresh numbers and carry variable labels. |
| speaker and portrait | `importMapSpeakers` | Bind to the new unit number in the staged project. |
| edit history | `GroupEdits` | Stage names and imports with the paste and trigger copies. |

## Proof

| test | rules |
|---|---|
| `TestRegionCopyCarriesLocalTriggersAndSpeakersInOneUndo` | 1, 2, 3, 4, 5, 6, 7, 8, 9 |
| `TestRegionCopyOpensOnlyTheClosedSecondGameTarget` | 1, 2, 3, 4, 5, 8 |
| `TestSecondEditorOffersChangeReportAndGroupedEdits` | 5 |

Release tests at the release: none.

## Open debt

none
