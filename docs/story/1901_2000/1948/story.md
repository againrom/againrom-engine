# Session shop restock on a timer and the settled inn and shop answers

## Result

A shop on a second-game multiplayer map now restocks itself about every three minutes while nobody is in it, as the
original does. A shop with a customer waits and restocks when the customer leaves. A finished Inn quest can offer an
ally, an unsummoned unit that joins the player. The Inn's upgrade stops at the piece's maximum by the install's
build profile. A character loaded for a session has an item over its capacity trimmed. Three answers needed no change.

## Authority

- Owner: «есть ощущение что вы не сделали restock мультиплеерных магазинов раз в N секунд, пока никого нет в
  магазине»; the answers of the open questions go in one batch per research landing.
- Claims: R2-ENGINE-4238 (restock), R2-ENGINE-4230, R2-ENGINE-4231 (ally), R2-ENGINE-4232 (undead gates),
  R2-ENGINE-4233 (potion gate), R2-ENGINE-4234 (upgrade step), R2-ENGINE-4235 (item over capacity),
  R2-ENGINE-4236 (trade pages), R2-ENGINE-4237 (Outpost respawn flags).
- Rows: DIV-6372, DIV-6373, DIV-6374, DIV-6375, DIV-6376, DIV-6377; DIV-5667 and DIV-6231 narrowed.

## Rules

1. On a session map a stocked shop gains a pending refill at each world pass whose whole tick is a multiple of 180.
2. A pending refill waits while a customer's page is open or waiting at that shop; the leave then runs it.
3. The ally entry follows the experience entry only if the owner holds no unsummoned unit of a chooser class.
4. The ally is the first Units row of the top experience value up to reward over 16; taking it adds that unit.
5. In an English install the upgrade gives the whole cap below the maximum; in a Russian one it brings a piece back.
6. A stored character's equipment loaded for a session loses 1 from its first effect while its capacity is below 0.
7. The undead hunt gate takes classes 0x52 to 0x62, the later gates 0x52 to 0x63; shop kinds open pages 1 to 3.

## Code

| kind | its one builder | change |
|---|---|---|
| session shop refill | `pkg/game/missionshop.go:40` tickShops, `:61` refillShops | timer and leave over the one refill |
| session clock | `pkg/sim/sessionclock.go:169` WorldPassJustRan | world pass and whole tick |
| inn reward list | `pkg/sim/innally.go:55` innAlly, `pkg/sim/innquest.go` preparePrizes | ally entry as data rows |
| inn upgrade step | `pkg/shopstock/enchantrow.go:131` StepLimit | build profile rule (`InnEnchantOvershoot`) selects the step |
| item capacity check | `pkg/mapload/itemcapacity.go:15` LowerOverCapacity | session load of items |
| class gates, shop pages | `pkg/sim/innquest.go:245`, `pkg/sim/buildingvisit.go:22` | none, already built |

## Proof

| test | rules |
|---|---|
| `TestSessionShopRefillsOnTheTimerUnlessThePageIsOpen` | 1, 2 |
| `TestInnAllyEntryChoosesByExperienceAndJoinsThePlayer` | 3, 4 |
| `TestInnEnchantRewardCopiesWornItemAndWearsIt` | 5 |
| `TestEquipmentInstanceStoresAggregateOrdinaryAndCastEffectPrices` | 6 |
| `TestSessionInnGatesRefuseOffersAndHuntCountsEveryKill` | 7 |

Release tests at the release: reached, not run, the shop and inn tests of the shop reload and shared town chain.

## Open debt

- DIV-6372 period in seconds, DIV-6373 ally cell art, DIV-6374 potion entry, DIV-6375 exempt items.
