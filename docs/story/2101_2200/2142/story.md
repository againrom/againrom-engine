# Worn bonuses take effect in order

## Result

A hero can wear an item with several bonuses and see each limit applied in turn.
An absorption penalty that reaches zero leaves the next bonus intact.
A mage at full mana can put on an item that raises the maximum and take it off without losing mana.
A fighter can save and load with negative mana after removing gear.
Removing enchanted armour can change the element of the next blow.

## Authority

- Owner approved the audit proposal to join the rules for what a worn item does to a person.
- ITEM-EFFDISP-075, ITEM-EFFKEY-147 and ITEM-EFFARM-146 give the fields, gates and common derive.
- ITEM-EFFSYM-148, ITEM-349 and SAV-EQUIPEFFECT-553 give the order, limits and removal assignments.
- HERO-MOD-016, MAGIC-476 and MAGIC-484 distinguish the Human fold from creature fields.
- R2-ENGINE-1166 and R2-ENGINE-949 give the second game's arms and the English speed check.
- R2-ENGINE-3046 gives the stat byte exception in Russian, with Medium confidence in English.
- R2-ENGINE-2262 confirms the direct mana arm has no class or maximum test before the add.
- R2-ENGINE-2234, R2-ENGINE-4858 and R2-ENGINE-6000 give protection, skills and range operands.
- R2-ENGINE-2975 and R2-ENGINE-3588 establish the elemental slot and its survival after armour removal.
- DIV-7018 and DIV-7019 retain whole numbers and the existing permanent stat limits.

## Rules

1. A fighter and a mage each get their own skill bonuses when putting on and taking off the same gear.
2. A single-use stat gain changes the live stat and leaves the equipment modifier alone.
3. Absorption and protection stop at zero after each add. Physical protection keeps its own record word.
4. Except in Russian ROM2, speed above 24 clears before the next effect on the same item. Separate items add.
5. Each direct health or mana change stops at the current maximum. A maximum lift moves both values.
6. Direct mana changes have no class gate, even at zero maximum. Only a mage gets the mana lift.
7. Changing one piece of armour writes its last element on removal and then the new piece's element on wear.
8. Potions and spell effects keep their own admission rules and share the destinations of worn bonuses.
9. An unknown modifier byte stays unknown until a known write or reconstruction supplies it.
10. Negative mana survives a world, mission or town save. Finishing a mission still refills survivors to maximum.

## Code

| kind | its one builder | change |
|---|---|---|
| effect | `pkg/sim/worneffect.go` WornEffectOf | One row per key, including empty arms |
| source | `pkg/sim/sourceitemeffect.go` sourceItemEffect | Apply the row before each derive |
| native | `pkg/sim/nativeitemeffect.go` nativeItemEffects | Keep the known mask through each store |
| sheet | `pkg/mapload/effectapply.go` ApplyItemEffects | Fold speed per item and add the totals |
| pools | `pkg/sim/item.go` applyEquipmentItemState | Carry the current ceilings through the list |
| elements | `pkg/mapload/rearm.go` KeepSecondaryDamage | Take the last assignment on one change |
| spells | `pkg/sim/effect.go` effectNumbers | Index the same rows in spell order |
| town | `pkg/game/currentcityparty.go` currentOrdinaryPartyState | Read signed mana before wide values |

## Proof

| test | rules |
|---|---|
| `TestWornEffectCarriers` | 1, 3, 5, 6, 7, 9 |
| `TestWornEffectOrderAndLimits` | 2, 3, 4, 5, 6, 7, 10 |
| `TestCurrentHealthAdmissionTwoSAVCycles` | 10 |
| `TestCurrentCityNativeHumanWithoutLoadStillSaves` | 10 |
| `TestNativeMission1173MaintainedPoolsAndTypedLoad` | 10 |
| `TestMissionReturn1169NormalizesThroughInverseAndKeepsCurrentResidues` | 10 |
| `TestNativeItemHistoryAvailabilityAndDispatcherGates` | 1, 3, 4, 9 |
| `TestEffectNumberTableKeepsItsPartialDomains` | 8 |
| `TestChargesOnlyStatPotionAddsInFullAboveTheCap` | 8 |
| `TestEffectRearmMatchesLanding` | 8 |
| `TestElementalArmourRemovalAndSkillRaiseKeepSecondaryDamage` | 7 |

Release tests at the release: `TestReleaseTownEquipAfterAReturnSavesAsSAV`,
`TestReleaseGeneratorDollHoverShowsWornItemInformation`.

## Open debt

- Across two items, rebuilt live speed may differ from the modifier block. Slots do not record wear order.
- Research on price and kill worth waits for HERO-216 and HERO-268 to be reconciled.
- Negative teaching lookups and simultaneous armour swaps need witnesses listed in the review's PLACES.md.
