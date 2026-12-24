# A thing keeps its own room for magic

## Result

Every weapon, shield and piece of armour has room for a certain amount of magic, and the magic put on it in a
shop can use that room up. A thing now keeps its own room in the bag, on the body, on the ground, in the shop, in
town and in a mission, and every save writes it. Before, a save made in town gave each thing the room of a new one.
In the English second game the inn's enchantment reward now goes by the room the worn thing really has.

## Authority

- `DIV-4391`: a town LOAD forgot the word, and the next SAVE wrote a new item's.
- `R2-ENGINE-5645` (High / Medium), `ITEM-ARMFILL-032`: the word is set when the item is made, by both games.
- `SHOP-EFFCAP-069` (High), `R2-ENGINE-711` (High / Medium): the shop's last step takes the effects from it.
- `R2-ENGINE-4235` (High / Medium / Unknown): a stored character's item has its effects taken from it.
- `R2-ENGINE-3890` (High / Medium / Unknown): the English Inn reads the word, the Russian one counts it anew.

## Rules

1. When a file is loaded, each piece holds its own capacity, and every SAVE writes it, in both games.
2. When a piece has no capacity of its own, SAVE writes a new item's.
3. When a shop's enchantment runs to its end, the piece's capacity loses the effects; when it ends early, it does not.
4. When a session reads a stored character, each piece with effects holds what they leave.
5. When the English Inn offers the enchantment, it counts with the piece's own capacity.
6. What a removed body still holds, and a mission an older engine saved, get a new item's capacity.
7. A piece keeps the capacity an enchantment left it on the shelf, in the pack and after a sale.
8. The Russian Inn counts a new item's capacity less the effects and lowers the copy's.

## Code

| kind | its one builder | change |
|---|---|---|
| item value | `Bytes` in `pkg/itemvalue` | holds the own capacity beside the loaded bytes |
| saved item reader | `piece` in `pkg/formats/sav/party.go` | reads the word for both games |
| new item's word | `NewItemCapacity` in `pkg/mapload/itemcapacity.go` | the one rule, the Inn's too; a loaded equal word is dropped |
| item record writer | `savedCurrentItemRecord`, `nativeCityItemObjects` | write `SavedItemObject.CapacityWord` |
| shop enchant | `Enchant.Apply` in `pkg/shopstock` | answers the capacity left |
| second shop's bag unit and capacity | `unit`, `FromInstance` in `pkg/secondshop/bag.go`; `levelProduct` in `pkg/secondshop/shop.go` | carry the item's words both ways; a mod pair's own number first |
| Inn enchant | `innEnchantCopy` in `pkg/sim/innenchant.go` | reads or counts the capacity |
| World byte form | `appendROM2MissionSave` in `pkg/sim` | one more list, only where a piece holds the word |

## Proof

| test | rules |
|---|---|
| `TestPiecesKeepTheirOwnCapacity` | 1, 2, 3, 6, 7 |
| `TestInnEnchantCountsWithThePiecesOwnCapacity` | 1, 5, 8 |
| `TestEquipmentInstanceStoresAggregateOrdinaryAndCastEffectPrices` | 4 |

Release tests at the release: none of its own.

## Open debt

- DIV-7166: the Russian Inn's count is not stored in the worn pieces it passes over.
- DIV-7167: a save an older engine wrote holds a new item's word for a shop's enchanted piece, and it is read as it
  stands. In a mission it saved, the piece holds no word of its own.
- Owner-accepted, no debt: DIV-7167.
