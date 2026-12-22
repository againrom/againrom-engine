# A mod adds treasures: items to sell with a name, a price and a picture

## Result

A mod can add treasures: items that exist only to be sold, each with a name, a price and a picture.
A treasure lies in the pack, can be placed on a map on the ground or in a sack, and can be given by a
script. It cannot be worn or used. Every shop buys it for half its price, rounded up, and never sells it.
The editor's Items page adds, edits and removes treasures, and a save that holds one is written as SAVX.

## Authority

- Owner: «Добавляем создание новых предметов, пока ограничимся некими
  "предметами для продажи" -- то есть что-то типа Сокровище.
  Это всего лишь цена, название, картинка. Надеть нельзя.»
- Owner, SAVX: «Только если не помещается»: a state that does not fit SAV is written
  by the one producer as SAVX under `.savx`; a state that fits stays `.sav`.
- `ITEM-MAGVAL-090`: a carried row's parameter 0 is the item's value; `SHOP-SELL-010`: a sale pays
  ceil(quantity x price / 2); `ITEM-DOC-053`: the documents gate's rows; `ITEM-CODE-029`: a carried code
  spends its low byte on the row; `R2-ASSET-421`: the second game's 96 carried rows.

## Rules

1. When a mod's items file holds a `[[treasure]]` row with key, name, price and sprite, the game has that item.
2. When a treasure row lacks a key or carries an unknown one or a bad value, the mod is refused at its file and line.
3. When a treasure is in the pack, it cannot be worn, used or read, and opens no documents panel.
4. When a treasure is sold, the shop pays half the quantity times the price, rounded up, and shelves it nowhere.
5. When the carried table has no free row up to 127, the mod is refused at the treasure's file and line.
6. When a state holds a treasure, the Save window, a named save and the mission-start save write `.savx`.
7. When a state holds no treasure, the save is written as before under `.sav`; LOAD of a `.savx` restores it.
8. When the Items page adds a treasure from a picture, it is one step; price, name and removal edit it.
9. When a mod holds a treasure, the map editor's item choices offer it.

## Code

| kind | its one builder | change |
|---|---|---|
| item reader and writer | `pkg/mod/items.go` `ParseItems`, `pkg/mod/itemwrite.go` `itemSourceRows` | `[[treasure]]` table, `TreasureRow` |
| item layer | `pkg/game/moditemlayer.go` `setModItems` | treasure record; carried row overlay, name, icon, `ModItem.Treasure` |
| shop's sale rule | `pkg/game/shopdeal.go` `sell` | `unshelved` rule field, set in `Shop.rules` for both games |
| SAV/SAVX producer | `pkg/game/currentsave.go` `ExportCurrentSave`, name `saveExtOf` | extension read from the mod mark's item record |
| mod mark item record | `pkg/game/modmark.go` `standInModItems` | a treasure is its own stand-in; `markHoldsOwnItems` |
| Items page | `pkg/game/mapeditormoditems.go` `itemsFields`, `itemsDraft` | `new.treasure`, `treasure.KEY` rows |
| editor page table | `pkg/ui/mapeditorcommandpages.go` `modRowPages` | treasure adds and copies |

## Proof

| test | rules |
|---|---|
| `TestParseItemsReadsMaterialsAndWeaponRows`, `TestParseItemsRefusesBadMaterialsAndWeaponRows` | 1, 2 |
| `TestItemsWriterKeepsTheBytesOutsideTheFieldsItChanges` | 1, 8 |
| `TestATreasureIsSoldForHalfAndNeverWornOrShelved` | 1, 3, 4, 5 |
| `TestSaveExtensionRule` | 6, 7 |
| `TestItemsPageImportsASpriteByTheLayersRule`, `TestModRowPagesAreOneTable` | 8, 9 |

Release tests at the release: `TestReleaseModItemShopEquipSaveAndLoad`,
`TestReleaseModWeaponRowIsSoldWornAndSavedInTheTown` (en, ru); no release test holds a treasure yet.

## Open debt

- The quick and timed save slots keep their `.sav` names for a state holding a treasure (BACKLOG item to open).
- No release witness sells or saves a treasure on an install (BACKLOG item to open).
