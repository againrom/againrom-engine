# A mod names a finished magic thing once and uses it everywhere

## Result

A mod gives a sword, a coat or a ring its own magic, name, picture and price in one row.
Shops, loot, rewards and the dress of creatures and heroes then take it by that name.
Its spell may work on only some of the blows, by a chance the author sets.
A shop can always have chosen things on sale, or only after a mission is won.
Both games have this, and the editor shows such things among the other items of the mod.

## Authority

- Owner: a mod names a finished magic thing once, and shops, loot, rewards and dress take it by that name.
- Owner: a mechanic is common to both games until claims of both sides separate it. No claim separates this one.
- `ITEM-CASTLINK-076`: a weapon's spell is its first Effect of kind 41; no reader of the byte at +0x41 is named.
- `R2-ENGINE-1829`: a blow that wounds casts the weapon's spell.
- `SHOP-173`, `R2-ENGINE-471`: an entry draws the stock anew when the first shelf is empty.
- `R2-ENGINE-402`, `R2-ENGINE-403`: the second game's bag holds an item with its whole Effect list.

## Rules

1. When a place takes an item name, the key and the shown name of a thing both give that thing, dress included.
2. When an item has a thing's code and Effect list, it shows the thing's name, picture and price.
3. When a map or its script holds a thing's number, the unit made is the thing.
4. When a bonus, a power or a chance is past its bound, the row is refused with the bound in words.
5. When a weapon sets a chance, a wounding blow draws once and casts below it; no other weapon draws.
6. When a mage holds a weapon with a chance, the mage strikes with it; the card and the picture follow the blow.
7. When a shop row of things stands, each entry finds one unit of each on its shelf, and none twice.
8. When a row's town or condition stops holding, the next entry takes its unit off the shelf.
9. When a town is saved with a thing in the pack, the LOAD brings back the same thing.
10. When two things of one base have one number, the load is refused naming both keys and the `number` key.
11. When a thing has no magic, the shown and the charged price are the author's, for each item of its pair.

## Code

| kind | its one builder | change |
|---|---|---|
| item name reader | `CheatItem`, `itemHead` in `pkg/mapload` | both ask `thingByName` first |
| item from a code | `ItemInstanceFromCode` in `pkg/mapload/itemeffects.go` | a thing's number makes the thing |
| item rows of a mod | `setModItems` in `pkg/game/moditemlayer.go` | `buildThings`; `shop = false` of a weapon row |
| pair price | `PairNumbers` in `pkg/data` | `WithPairPrice` for a thing with no magic |
| items file | `itemKinds`, `itemSourceRows` in `pkg/mod` | the `[[thing]]` table |
| weapon spell | `weaponRiderApply` in `pkg/sim/spell.go` | the chance |
| offer rows | `offerTables`, `layerOffers`, `innState.admits` | a shop row of things |
| shop stock | `Shop.shelves` through the profile's `shelve` and `put` | `shelveGoods`, `dropLapsedGoods` |
| second game's bag | `secondshop.Unit`, `FromInstance` | a weapon keeps its bonuses beside its spell |
| items page | `itemsFields` in `pkg/game/mapeditormoditems.go` | the fields of a thing |

The bag row changes the second game without a mod: before, a weapon with a spell lost its other bonuses there.

## Proof

| test | rules |
|---|---|
| `TestANamedThingIsOneThingWhereverItIsNamed` | 1, 2, 3, 4, 6, 7, 8, 9, 10, 11 |
| `TestAWeaponCastsItsSpellByItsChance` | 5, 6 |

Release tests at the release: `TestANamedThingIsOneThingWhereverItIsNamed` on the Russian and English installs.

## Open debt

- A character file of a network game drops the spell of a weapon with a chance (DIV-7156).
  The item left is not the thing: its name, picture and author's price are lost too.
- One base row has at most 48 things.
- A thing made of a row a mod adds follows that row's item code, which load order gives.
- A shop met on a map takes no shop row of things.
- The Towns page keeps the shop rows of things in the file and does not show them.
