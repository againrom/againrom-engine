# A smithy on the town square

## Result

A map maker can offer a smithy in every town of either game.
The player chooses a piece, its quality and material from the choices the game and mods supply.
The card shows the price and warns when the hero cannot wear the piece.
A hero with enough gold can buy it for the pack.

## Authority

- Owner: «сделать скажем кузницу, где герой выбирает условно rarity, material, shape
  или что там и получает этот предмет за деньги».

## Rules

1. A list follows the selected slot, row and tier. Unknown filters report the word. A known list may be empty.
2. A lookup reads a gift word. With a tier or material it requires a pair of the row and returns None for a miss.
3. Equipment gives the card base numbers and deducts shop points from capacity. Other items have zero capacity left.
4. Events read the same words and numbers as windows. Only a window or press can read names and hint lines.
5. The checker warns about unknown literal choices and missing pairs. An unknown gift remains an error.
6. The smithy shows gold, a picture with its hint, price and wear warning. The room provides Exit.
7. Buy checks the choices again. A nonpositive price or insufficient gold leaves gold and pack alone.
8. A successful purchase takes the stated price and gives the selected piece to the hero.
9. A list keeps its scroll bar inside its column and shows it only when more rows are available.

## Code

| kind | its one builder | change |
|---|---|---|
| item word | `mapload.ItemByWord` | read the word of the selected pair |
| lists | `data.CatalogueRows` and `data.RowPairs` | keep the choices with the table |
| item | `sim.Holdings` | resolve a reference by word or by place |
| card | `mapload.ItemBasePairs` | share the numbers with the hint |
| effect points | `shopstock.Enchant.Points` | count for the shop and the script |
| captions | `itemGroupText` and `itemKindName` | use the editor names |
| picture | `itemIcon` and `modGear.namedCell` | supply one cell without a pack |
| sale | `modrt.actCall` | the example uses pay and give_item |

## Proof

| test | rules |
|---|---|
| `TestScriptItemCatalogue` | 1, 2, 3, 4, 5 |
| `TestScriptFieldsMatchGuide` | 4 |
| `TestTownCommandsStopAtTheFailingLine` | 5, 7 |
| `TestForgeExample` | 1, 6, 7, 8 |
| `TestTownRoomFromSquareToExit` | 9 |

Release tests at the release: `TestReleaseModMaterialPairStatesItsOwnNumbers`,
`TestReleaseSecondShopStocksUnderModItems` and `TestReleaseModPageFromFileUsesSettingsWindow`.

## Open debt

none
