# An enchanter for a town

## Result

A map maker can offer an enchanter in every town. The player chooses a worn item and sees which effects fit.
The card shows the result and the fee. The hero keeps wearing the changed item after the purchase and after loading.

## Authority

- Owner: «например хотим enchanting, скажем, для удобство можно чантить только одетые вещи выбранного персонажа,
  далее мод проверяет capacity, и если можно, то можно купить какой-то эффект, заменив, либо улучшить эффект».

## Rules

1. Only a single worn weapon, shield or piece of armour of a living hero qualifies, including extra wear positions.
2. A new effect needs shop weight, compatibility and its minimum. A cast can only gain power. A range keeps its spread.
3. Each choice gives the least and greatest allowed amounts, `minimum` and `limit`. A raise starts at 1.
4. The list and preview respect the ceiling and capacity including cast power. The inn keeps its own reward limits.
5. Events and windows see the same numbers. Only windows and presses show item and effect names and card lines.
6. The town checks the hero, place and item again. A refusal leaves the item and purse as they stood at that call.
7. A purchase keeps the piece in place, updates its price and preserves current life and mana within the new limits.
8. A changed thing keeps its name and face with one mark. The card hides the mark even when the mod is off.
9. A changed thing's word includes the new effects where they have a written form.
10. The example lists amounts as numbers starting at `minimum` and shows the proposed item and price.
11. An unpaid order leaves both the item and the gold alone.
12. Both games keep the bought effect and price through a save and load. A named thing keeps its face in the bag.
13. The checker warns about unknown literal effects in questions and rejects them in commands.

## Code

| kind | its one builder | change |
|---|---|---|
| Effect weights | `shopstock.Enchant.weights` | Read the shop column for a choice or a draw. |
| Capacity | `sim.EnchantLeft` | Count the effects for loading, the inn and scripts. |
| Effect change | `sim.ItemInstance.RaiseEffect` | Raise one operand and settle the capacity word. |
| Offer | `sim.ItemInstance.Enchant` | List legal changes or make the proposed piece. |
| Named item | `data.ItemCode.SplitThingMark` | Separate the face from the effects for the bag, card and enchanter. |
| Script calls | `modrt.enchant` | Check arguments and return choices, a preview or a town command. |
| Worn item | `game.shopController.wearOver` | Return the changed piece in the same shop transaction. |
| Preview art | `game.FrontEnd.wireMenuArt` | Supply scroll frames to the editor too. |

## Proof

| test | rules |
|---|---|
| `TestWornEnchantments` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 13 |
| `TestInnEnchantCountsWithThePiecesOwnCapacity` | 4 |
| `TestScriptFieldsMatchGuide` | 3, 5 |
| `TestTownCommandsStopAtTheFailingLine` | 6 |
| `TestEnchantExample` | 3, 5, 7, 10, 11 |
| `TestTownSaveKeepsBoughtEnchantment` | 8, 9, 12 |

Release tests at the release: none.

## Open debt

none
