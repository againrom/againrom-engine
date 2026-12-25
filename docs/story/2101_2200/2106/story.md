# A mod changes a material or a tier once for every item of it

## Result

A modder makes adamantium lighter, steel dearer or elven things stronger in one place, in either game.
Every sword, shield and armour of that material or tier follows.
The change shows in shops, on item cards, on heroes, on the creatures and people of maps and in random finds.
The Items page of the map editor lists the materials and tiers with their seven numbers.
Without such a change every number stays what it was.

## Authority

- Owner: a mod must be able to change each material and its parameters, and the factors of the tiers the same way.
- `ITEM-SCALE-017`, `ITEM-LADDER-019`: a number is the row's column times the tier's and the material's factor.
- `R2-ASSET-029`, `R2-ASSET-421`: the second game holds the same two tables.
- `ITEM-DISPNAME-036`, `ITEM-NAMEKEY-037`: an item's name is a whole line per code, not built of the material's word.

## Rules

1. A row of `data/factors.toml` names one material or one tier and any of seven factors. The rest stay the install's.
2. A factor is a number of 0 or more, with or without a fraction. Counting stops at 2147483647.
3. Every reader of an item's number sees the changed factor: price, weight, damage, to-hit, defence, absorption, mana.
4. A pair's own number stands. A changed or added row is counted from the install's factors, then scaled by the mod's.
5. An item past weight 30000, mana 30000 or a fire or water damage of 255 is refused at the factor's line.
6. Two mods on one factor of one entry follow `load-after`, else the launch is refused with both names.
7. A name the open game lacks is refused in words with the names it has.
8. The second game's shop cell shows the counted price of an item whose tier or material has a changed price.
9. The Items page shows the game's own factor in an empty field. Undo and save are those of the page.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `dataKinds`, `rowKind` with `factorKind` | one row; `rowKind` reads fractions and merges over a layer 0 |
| TOML value | `parseTOMLValue`, `rewritePair` | a number with a fraction, only in a file that states it |
| table under a mod | `data.RowOverlay` | a row's factors and entry 0; `InstallScale` is the table beneath |
| apply step | `modDataAppliers` | `setModFactors` before the items, `settleFactors` after them |
| fire and water check | `byteDamage` | one test for a weapon row, a change, a thing and a factor |
| second game's shown price | `Tables.ShownPrice` | a changed price factor leaves the install's item record |
| starting weapon | `resolveWeaponForSlot` | counted again when a factor changed |
| editor page | `itemsRows` with `itemFactorPick` and `itemFactors` | one choice of materials and tiers, seven number fields |

The network compare and the save's mod mark take the file as state data of the mod set, as for the other kinds.

## Proof

| test | rules |
|---|---|
| `TestAModStatesTheFactorsOfAMaterialAndATier` | 1, 2, 6, 7 |
| `TestAChangedFactorMovesEveryItemOfIt` | 1, 3, 4, 5, 8 |
| `TestReadWriteItemsPage` | 9 |
| `TestEveryDataKindIsDeclaredWhole`, `TestModsDocListsTheDeclaredKinds`, `TestModsDocListsFixedTree` | 1 |

Release tests at the release: none.

## Open debt

- The second game's shop cell still shows the install's price of a row a `[[change]]` prices; it waits for a hotfix.
