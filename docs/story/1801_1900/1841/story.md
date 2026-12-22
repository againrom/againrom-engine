# A second-game map gets text limits, a group win and the Bridge brush in the editor

## Result

On a second-game map the editor now stops a player name at 32 bytes and a script node's name and texts at 64,
the widths the file holds; a trigger's name stops at 64 of its 128 bytes by choice. The pack title stops at
1024 bytes, and a message page refuses at typing a letter its font cannot show. The script panel adds a win
that comes when a group has no living or unconscious member left. The Bridge brush paints, joins and erases
bridges there, the installed ones included. The report rule for two sacks on one cell stays off.

## Authority

- Owner: «Паритет редактора rom2 достигнут?», «Запускай»; census rows 16, 71, 82, 84.
- Text widths: `R2-ENGINE-2288`. Group count: `R2-ENGINE-2285`; one number of two owners: `R2-ENGINE-2280`,
  `R2-ENGINE-085`. Bridge: `R2-ENGINE-1288`, `R2-ENGINE-2137`, `R2-ENGINE-2291`, `R2-ENGINE-1802`.
- Sacks: `R2-ENGINE-2287` states a repeated item in one sack, not two sacks on one cell.
- `DIV-5744`: second-game text takes the first game's code page. `DIV-5745`: the trigger name keeps 64 of
  its 128 bytes. `DIV-5746`: the bridge brush takes the first game's stamp and owner slot 1. `DIV-5747`: a
  group win on a number two owners hold counts one of the two groups, as the original's does.
- `DIV-5748`, `DIV-5749` unused and returned.

## Rules

1. On a second-game map a player name takes at most 32 bytes; a node name, node text and trigger name 64.
2. On a second-game map a character with no Windows-1251 byte takes no input in those fields.
3. The script panel of a second-game map adds a group win: check 1 on the picked unit's group, equal to 0, once.
4. The second game's structure win stays absent and refused.
5. The Bridge brush on a second-game map paints kind-0x21 records that cover the stroke, word 0x0c zero, a fresh id.
6. A record of kind 0x21 or with bit 24 is a bridge to the brush: a stroke joins it and the right button erases it.
7. A structure out of the stroke's reach keeps its bytes; a stroke value other than paint or erase is refused.

## Code

| kind | its one builder | change |
|---|---|---|
| input rule table | `pkg/game/mapinputrules.go` `InputRule` | seam in the second row's list; with it the pack title's 1024 bytes and the page body's font test |
| arm table | `pkg/mapedit/arm.go` `armTable` | second-game group row; panel text in `addTexts` |
| structure card | `pkg/mapedit/second.go` `secondStructureExtFields` | size words keyed `width` and `height` |
| read kind | `pkg/mapedit/structure.go` `StructureKind` | row hook `secondReadKind`; brush, fence, reshape, length |
| bridge plane rule | `pkg/mapedit/second.go` `planes` | `PlaneStructure` takes 0 and 1 |
| new structure record | `pkg/mapedit/structure.go` `NewStructureRecord` | row hooks and the row's `freshWord` |

## Proof

| test | rules |
|---|---|
| `TestSecondMapTextFieldsTakeTheirFileWidths` | 1, 2 |
| `TestSecondMapGroupWinArmIsWrittenAndReadBack` | 3 |
| `TestSecondMapRefusesTheArmsItsTableLacks`, `TestSecondGameArmsAreWrittenAsOneEditEach` | 3, 4 |
| `TestSecondMapBridgeBrushLaysKind33Buildings` | 5, 7 |
| `TestSecondMapBridgeBrushTakesABit24Bridge` | 6 |
| `TestSecondMapBrushRefusalsAndRandomHeights`, `TestSecondFormatPlaneRowsHoldBandAndValues` | 7 |

Release tests at the release: `TestReleaseSecondMapTerrainEditSavesAndReloads`,
`TestReleaseSecondMapEditsUnitStructureAndSackFields` (both moved here).

## Open debt

- Report rule `sack-duplicate` on a second-game map: waits for a claim on two ground sacks on one cell.
- A group win on a group number two owners hold counts one of the two groups, as the original does (`DIV-5747`);
  the panel's unit count names the units of both. Which group is counted waits for the run `R2-ENGINE-2280` names.
- The second game's text code page and its smallest bridge: the runs `DIV-5744` and `DIV-5746` name.
