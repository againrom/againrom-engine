# The Items page of the mod window is a grid of bases, qualities and materials

## Result

The Items page now shows one base at a time as a grid: a column for each quality and a row for each of
the sixteen materials, empty rows too. The base is chosen from folders by the slot it is worn in, with
how many cells of its grid are filled; the six weapon rows the game makes no item of sit in their own
folder. A filled cell opens its card with the picture, the name, whether the game has it, the numbers
the game computes for it, and a switch that takes a game item out of new shops.

## Authority

- Owner: «Да, по рекомендациям» on the seven questions of the item constructor design (batch 1218).
- Claims DAT-MATMASK-020 and ITEM-PICT-050: five masks per row, a bit per material, a picture where a bit is set.
- Claim HERO-APPEAR-051: the doll draws a worn item by its own code's figure sheet under four figures.
- Claims ITEM-224 and ITEM-225: shops test the mask, loading does not; a missing picture errs.
- Claim ITEM-SCALE-017: a cell's numbers are its base's scaled by quality and material.

## Rules

1. The page shows the chosen base's grid, a column per quality and a row per material, every material shown.
2. A cell the game has shows its picture; one the mod adds is ticked; one the mod switches off is marked off.
3. Pressing a filled cell opens its card with picture, name, state and the game's computed numbers, which nothing sets.
4. A game cell takes its own name or picture, or is switched off, each as one material record in one draft step.
5. An empty cell becomes an item only from a picture; without one nothing is written.
6. An empty cell of a row whose items the doll draws is shut, its tip says why, and a picture for it is refused.
7. The page's adders, records and the page read with every record keep working as before.

## Code

| kind | its one builder | change |
|---|---|---|
| mod page grid | `pkg/ui/mapeditormod.go` `modGrid` | lays a matrix from the field's column and row heads |
| items page | `pkg/game/mapeditormoditems.go` `itemsPage` | records become blocks; every row for the page read, else `itemsGrid` |
| items page grid | `pkg/game/mapeditormoditemgrid.go` `itemsGrid` | base choice, grid, cell card |
| install item list | `pkg/game/mapeditormoditems.go` `installItems` | takes the weapon rows of no item, marked empty |
| items file writer | `pkg/game/mapeditormoditems.go` `writeItemsDraft` | the cell edits and the picture import write through it |
| game item change | `pkg/game/mapeditormoditemgrid.go` `newItemChange` | one builder for the adder and Base properties |
| material record | `pkg/game/mapeditormoditems.go` `newItemMaterial` | takes a cell and allow; the adder and the cell edits call it |

## Proof

| test | rules |
|---|---|
| `TestItemsPageGridMakesAPairWhereTheDollDrawsIt` | 1, 2, 4, 5, 6 |
| `TestItemsPageOpensCellsOnlyOfRowsTheDollNeverDraws` (install, en and ru) | 6 |
| `TestItemsPageAddsChangesAndSwitchesOffRows`, `TestItemsPageListsTwoRecordsOfOneGameItemAsTwoRows` | 7 |
| `TestReadWriteItemsPage`, `TestItemsPageOffersEveryInstallItemByTheGamesName` | 3, 7 |

Release tests at the release: none.

## Open debt

- A pair a mod adds to any of the 60 install rows with items gets no figure sheet, so the doll would not draw it;
  those cells stay shut until the item layer serves a sibling pair's sheets (census in the lane notes).
- Part 2 (DIV-6685..6687): material records for added armour, weapon enumerations, weapon changes.
- Second game: the grid shows five qualities; Bad and Good and the explicit item list wait for their own story.
- New base with free rows count, and the five adders replaced by the grid, wait for part 2.
- An added weapon's cell card shows no numbers: the editor has no lookup of the row the item layer gives it.
- The grid was not seen on screen in this lane (no window); its look at 1920x1080 waits for the owner's check.
