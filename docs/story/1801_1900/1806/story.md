# Second-game sack items are pictured and grouped

## Result

On a second-game map the editor offers a sack's items as the first game does: each item shows its inventory picture,
and the items sit in blocks by kind, such as daggers, helms or scrolls. Every one of the 491 items of the second game
has a picture and a block. A sack's contents are read and written as before.

## Authority

- Owner: «сперва достигаем паритета по этим пунктам в rom2 редакторе»; the second game is the same shape as the first.
- R2-ASSET-420, R2-ASSET-421: an item ID splits into kind, class, material and row; the kind is the Data.bin Slot.
- R2-ASSET-422, R2-ENGINE-2061: the picture name is built from the ID alone (Medium for the program's path join).
- R2-ASSET-419, R2-ENGINE-2060: `itemname.txt` line i names ID i (Medium for the line join).
- DIV-5442: the Medium picture and name joins are taken as the rule.

## Rules

1. When a second-game sack item is chosen, the choices are grouped by the Data.bin row of the item's kind.
2. Every choice names its picture by material, kind, class and row; a magic item by material, kind and low byte.
3. Every item of the second game's table is in exactly one group and has a picture on an installed root.
4. A first-game sack keeps its choices, groups and pictures.

## Code

| kind | its one builder | change |
|---|---|---|
| sack item choices and groups | `itemChoiceGroups` over `DecodeItem` | none: the second game already reaches it |
| item picture loader | `itemIcon` over `data.ItemIconPath` | none: the name rule is the first game's |
| second-game item catalog | `recordCatalog` "item" over the item-name table | none |
| sack field window | `mapedit` field table, `fieldChoiceOffer` | none |

## Proof

| test | rules |
|---|---|
| `TestSecondSackItemChoicesAreGroupedByKind` | 1 |
| `TestSecondSackItemChoicePicturesFollowTheNameRule` | 2 |
| `TestReleaseSecondSackItemChoicesAreGroupedAndPictured` | 3 |
| `TestEditorItemGroupsPartitionCodesByKind` | 4 |
| `TestEditorItemChoicePicturesUseInventoryCache` | 4 |

Release tests at the release: `TestReleaseSecondSackItemChoicesAreGroupedAndPictured` on ROM2 EN and RU.

## Open debt

- The original's path join and line helper are unread (R2-ASSET-422, R2-ENGINE-2060); DIV-5442 stays open.
- Material blocks are not shown in either game; kind blocks only, as the first game's editor does.
