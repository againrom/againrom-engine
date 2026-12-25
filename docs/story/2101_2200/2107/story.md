# A mod adds a material of its own

## Result

A modder names a new material, the word its items carry and the game material it starts from.
Swords, shields and armours of it then exist in both games.
Shops sell them, and maps, triggers, dress and random finds give them.
They have a name and a picture, are worn, enchanted, sold, saved and loaded.
The Items page of the map editor adds and removes such a material and shows it in the table of every item.

## Authority

- Owner: a mod must be able to add extra materials, with any of the seven factors.
- `DIV-7503`: an item of an added material holds the base pair's code and a number of the material.
- `DIV-7504`: a map and a script hold that number in the upper half of theirs.
- `ITEM-SCALE-017`, `ITEM-LADDER-019`, `R2-ASSET-029`: a code's material has four bits, all sixteen values are taken.
- `ITEM-LOAD-180`, `TRIG-ITEMBIND-121`: the original reads sixteen bits of a map's and of a script's item number.

## Rules

1. A `[[factor]]` row with `key`, `name` and `base` adds a material. A factor it leaves out is the base's.
2. Another mod changes it by its key. A key that is there already or a base the game lacks is refused in words.
3. Every row that takes the base takes the material, of the same tiers. A `[[material]]` row says otherwise for a pair.
4. The word stands in the item's name in the place of the base's word, in the form the item's name asks for.
5. A pair without its own picture shows the base pair's in the bag, on the figure and on the map.
6. Every reader counts the item by the material's factors: price, weight, damage, to-hit, defence, absorption, mana.
7. Both games' shops, random finds and the reward of an inn draw it as they draw the base.
8. A gear list, a shop row, a finished thing and a change of dress name it by its key before the item's name.
9. Every save holds the base pair's item, and its mark names the mod and the key. A load order moves no item.
10. In a mission and in town, a load without the material gives the base pair's item and lists the material. A mod that is gone and did more than add materials is refused, as before.
11. Without an added material every save, digest and network frame keeps its bytes.
12. The Items page adds, names and removes a material. One a finished thing, a character's dress or a shop's row names is not removed.

## Code

| kind | its one builder | change |
|---|---|---|
| item code | `data.ItemCode`, `data.ComposeItemCode` | 32 bits; the upper half is the material's number |
| item of the world | `sim.ItemInstance` | `Own`, written only where an item has one |
| item made of a code | `mapload.MakeItem`, `mapload.LootCode`, `bindParams` | take the whole code |
| table under a mod | `data.RowOverlay` | materials past the sixteen, and the ones a row takes |
| mod data kind | `factorKind` with `readFactors` | `key`, `name` and `base` |
| mod items | `setModItems` with `ownMaterialPairs` | names, pictures and masks of the new pairs |
| save mark | `modMarkItem` | the material beside the row; its item without the material is the base's |
| record field too narrow for its value | `wideTokenRow` | the item code beside the Token row |
| saved mod set | `mod.SetEntry` with `Tree.Rest` | what a mod does besides its materials |
| editor page | `itemsRows` with `itemFactors` and `itemGridField` | add, remove, word, base, a grid row |

## Proof

| test | rules |
|---|---|
| `TestAModAddsAMaterial` | 1, 2 |
| `TestAnItemOfAnAddedMaterial` | 3, 4, 5, 6, 7, 8, 9, 10 |
| `TestReadWriteItemsPage` | 12 |
| `TestMarshalledBytesArePinned`, `TestInstanceSurvivesEquipDropPickupAndDeathPour` | 11 |

Release tests at the release: none.

## Open debt

- No run in play has shown a picture of an added material yet; the pictures are the base pair's by address.
