# Every cell of an item's grid can become an item, and a weapon's choices are fields

## Result

Every empty cell of the Items page grid now becomes an item from a picture: the hero's doll draws the new
quality or material with the figure the base's own items are drawn with. An armour or shield the mod adds
fills its grid the same way. A weapon row the mod adds sets its kind, one or two hands, who may use it, its
swing and its rest, and a change of a game weapon sets its damage, to-hit, range and the same choices. A
change of any game item sets who may use it.

## Authority

- Owner: «Да, по рекомендациям» on the seven questions of the item constructor design (batch 1218), part two.
- Claim HERO-APPEAR-051: the doll draws a worn item by its code's figure sheet under four figures.
- Claims DAT-MATMASK-020 and ITEM-224: a row's masks, which the shop tests and loading does not.
- Claims ITEM-WEAPCOL-021 and ITEM-220: the weapon row's kind, swing, rest, hands and for-whom parameters.
- DIV-4005 (pairs on a shipped row), DIV-6685 (pairs on an added row), DIV-6686 (weapon choices),
  DIV-6687 (changes of a game weapon and of for whom).

## Rules

1. A pair a mod adds to a game row is drawn on each figure with the sheets of the row's first pair that has them.
2. No cell of the grid is shut: every empty cell takes a picture and becomes a pair the mod allows.
3. A material record may name an armour or shield row the mod adds; each allowed pair is an item of that row.
4. The common iron pair of an added armour or shield is the row itself: a material record of it is refused.
5. A weapon row and a change of a game weapon set kind, two-handed, for, swing and rest by word, refusing others.
6. A change of a game weapon sets damage, to-hit and range; a weapon key on an armour change is refused.
7. A change of any game row sets for whom; the page edits each key as a choice or a number.
8. An items file the mod already holds reads and writes back byte for byte.

## Code

| kind | its one builder | change |
|---|---|---|
| item layer | `pkg/game/moditemlayer.go` `setModItems` | added armour pairs; sheets candidates per pair |
| pair pictures | `pkg/game/moditemlayer.go` `servePairPictures` | the copied pair or the row's shipped pairs, first held |
| weapon parameter | `pkg/mod/itemrows.go` `WeaponParams` | five keys, words as data; `ChangeParams` the change's |
| items file reader and writer | `pkg/mod/items.go` `itemChangeFrom`, `pkg/mod/itemwrite.go` `writeItems` | change params |
| items page grid | `pkg/game/mapeditormoditemgrid.go` `itemsGrid` | no shut cell; added armour base |
| material record | `pkg/game/mapeditormoditems.go` `newItemMaterial` | first free pair from the base's masks |
| game item change | `pkg/game/mapeditormoditemgrid.go` `newItemChange` | its block edits the new keys |
| items file writer | `pkg/game/mapeditormoditems.go` `writeItemsDraft` | every new field writes through it |

## Proof

| test | rules |
|---|---|
| `TestItemsPageNewPairOfAnInstallRowIsDrawnWithItsRowsSheets` (install, en and ru) | 1, 2 |
| `TestItemsPageGridMakesAPairWhereTheDollDrawsIt` | 2, 3, 4 |
| `TestSetModItemsMaterialRefusals`, `TestSetModItemsAddsAWeaponRowFromABaseRow` | 4, 5 |
| `TestSetModItemsChangesExistingRows`, `TestSetModItemsChangeRefusals` | 5, 6, 7 |
| `TestItemsPageAddsChangesAndSwitchesOffRows` | 5, 6, 7 |
| `TestParseItemsReadsMaterialsAndWeaponRows`, `TestParseItemsRefusesBadMaterialsAndWeaponRows` | 5, 6 |
| `TestItemsWriterKeepsTheBytesOutsideTheFieldsItChanges`, `TestWeaponParamsAreTheClaimedColumns` | 5, 8 |

Release tests at the release: `TestReleaseModMaterialAllowedPairRollsShowsAndIsWorn`,
`TestReleaseModWeaponRowCopiesItsBaseWithTheStatedNumbers`, `TestReleaseModItemRowsLoadAnOldSave`.

## Open debt

- The card of a cell of an added armour or weapon shows no numbers: the editor has no lookup of the row the
  item layer gives it.
- Second game: seven qualities and the explicit item list wait for their own story.
- The grid and the new fields were not seen on screen in this lane (no window); their look waits for the owner.
- Lane notes: `review/editor-feedback-1218/story-2021/NOTES.md`.
