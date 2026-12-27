# The order of worn items

## Result

Fighters and mages keep their twelve equipment places.
Each worn item contributes its weight, protection and applicable magic in the same order as before.
Taking everything off and dropping loot still put the items in their usual order.
A save keeps empty places between items.

## Authority

- Owner on wear positions, for both games, «тогда и магия просто считается по всем позициям и все».
- The first step keeps the existing places and rules. Added positions follow separately.

## Rules

1. A fighter and a mage count all twelve places from the weapon to the boots, including empty places.
2. Each item contributes its weight once. The class chooses the skill bonuses. Armour and shield protection add up.
3. Removing all equipment proceeds in place order while the wearer lives.
4. Death removes eligible items from the second hand first, then the weapon, then the remaining places in order.
5. The shop and the inn keep the item in its own place, including its spell and any shared ownership.
6. Empty places keep their numbers in saves. A character file keeps worn items apart from the pack.

## Code

| kind | its one builder | change |
|---|---|---|
| worn set | `sim.Worn` over `wornInOrder` | visit each index and value, including holes |
| combat and load | `FoldWear`, `ApplyItemEffects`, `wornWeight`, `plainArmourChange` | fold the same places and classify a change in one pass |
| removal | `undress`, `dropTerminalLoot` | read live items and select the first hand for death |
| town and mission trade | `commitMissionWorn`, `cityShopFollowReceipt` | compare items and bind their occurrences by place |
| party spells | `joinedWornSpells` | keep existing source equipment on entry |
| doll | `composeFigure`, `wornItemLines` | visit coverage and tips in place order |
| item records | `eachOwnedItem`, `encodeItemState`, `writeSavEquipment` | retain ordinals and fixed record widths |
| character file | `firstLong`, `secondRecords`, `readsBack` | write and compare the same worn places |

## Proof

| test | rules |
|---|---|
| `TestWornOrderAndBonusesForFighterAndMage` | 1, 2 |
| `TestFoldWearAddsShieldAndArmourProtectionTogether` | 2 |
| `TestWornElementalEffectsApplyInConstructionOrder` | 1, 2 |
| `TestUndressActionPutsWornThingsInThePack` | 3 |
| `TestAKillDropsCarriedThenSlotTwoThenSlotOneThenArmourAscendingAndEmptiesTheBody` | 4 |
| `TestSourceEquipment1110DeathFreshContainerAndRefusal` | 4 |
| `TestCityShopSourceWornQuantitySurvivesColdMerge` | 5 |
| `TestGuestJoinKeepsHerWornWeaponAsHeld` | 5 |
| `TestInnEnchantRewardCopiesWornItemAndWearsIt` | 5 |
| `TestWornItemBytesKeepEmptyPlaces` | 1, 6 |
| `TestAWorldHoldingEquipmentRoundTripsByteIdentically` | 6 |
| `TestACharacterPastHisFileIsKeptWhole` | 6 |

Release tests at the release: `TestReleaseModItemShopEquipSaveAndLoad`, `TestReleaseModLayersPaintInOrder`,
`TestReleaseTownEquipAfterAReturnSavesAsSAV`, `TestReleaseTownHeroDollHoverShowsWornItemInformation`.

## Open debt

- Wear positions still need keyed items, doll controls, town, network, character files and SAVX together.
- The same change retires the old layers and revisits DIV-1870, DIV-1871 and DIV-1872.
- The editor page follows the playable change.
