# Both games follow the eight item, mana and experience rules

## Result

Book casts check and spend mana by the mage class bit rather than the mana pool, and school experience reads the
spell table mana cost. In the second game, Slow, Curse and Stone Curse award no attach experience from any cast
source (staff and book casts included); the first game keeps its award.

In both games a human's kill value stays at its stored value until he uses an item; wearing or taking off
changes nothing (an earlier engine's SAV holding 0 gets the derived value once at LOAD); an item cast with an
empty effect list or a non-spell first effect drops one unit without casting; charges-only potions and stat
effects apply directly without attaching; living fighters can drink mana potions.

## Authority

- Owner: «исследования и правки по заклинаниям», follow the eight item, mana and experience answers in both games.
- First game: `MAGIC-CAST-003`, `HERO-CLASS-020`, `MAGIC-501`, `MAGIC-TRAIN-018`, `MAGIC-ITEMTRAIN-116`,
  `HERO-453`, `HERO-209`, `ITEM-ARMFOLD-033`, `ITEM-259`, `AI-617`, `ITEM-260`, `MAGIC-502`, `ITEM-261`.
- Second game: `R2-ENGINE-2255` through `R2-ENGINE-2262`, amending `R2-ENGINE-544`, `R2-ENGINE-018`,
  `R2-ENGINE-487`, `R2-ENGINE-480`, `R2-ENGINE-405`, `R2-ENGINE-1831`, `R2-ENGINE-1164`, `R2-ENGINE-1695`.
- Divergences for Medium/Unknown parts: `DIV-5602`..`DIV-5611`; narrowed `DIV-5213`.

## Rules

1. Book-cast admission and debit test the mage class bit (bit 4) in both games, not the mana pool.
2. Book-cast school experience reads the spell table `ManaCost` and `School`, not the book cache, in both games.
3. Second game: Slow, Curse and Stone Curse give no attach award from any cast source, books included.
4. Kill value `+0x1c` is stored, refreshed at construction and item use, not by equip; an older SAVE's LOAD derives it.
5. An item cast with an empty effect list or a non-41 first effect drops one unit without casting in both games.
6. A charges-only potion applies once directly without attaching an effect and deletes the item in both games.
7. A charges-only stat effect (potions, loaded payloads) adds a signed delta, wraps the modifier, clamps at the derive.
8. A mana potion restores mana up to `MaxMana` on any living actor, fighters included, without a mage gate.

## Code

| kind | its one builder | change |
|---|---|---|
| cast admission and mana charge | `pkg/sim/nativeclass.go` `skillMage`; `pkg/sim/spellbook.go` `bookAffords`, `debitBook`; `pkg/sim/creaturespell.go:51` `bookCaster` | gate book-cast check and debit on actor class bit 4; `bookCaster` admits bit 4, a mana pool, or a creature with spell slots; `pkg/mapload/actorconstructor.go` sets bit 4 on a mask row |
| school experience award | `pkg/sim/skill.go` `awardBookCast`, `skillAwardProfile`; `pkg/sim/spell.go` `applyPointEffect` | read table `ManaCost`/`School`; disable attach award in second game |
| kill value | `pkg/sim/experiencevalue.go`; `pkg/sim/currentvalues.go` `restoreValues`; `pkg/game/originalactorregistry.go`; `pkg/game/savactorproject.go`; `pkg/sim/nativescalars.go` | keep stored `XPValue`, load `T1C`, derive it for an older SAVE (`XPValueKept` absent), write Human `T1C`, refresh on item use |
| item cast | `pkg/sim/usescroll.go` `beginScroll`, `scrollKind` | on a scroll-kind item, consume one unit and refuse the cast on empty or non-41 first effect; any other item is untouched |
| potion and well use | `pkg/sim/usepotion.go` `UsablePotion`, `applyPotion`, `applyUntimedPotionPool`; `pkg/sim/structureuse.go` | accept `EffectCharges`, drop fighter mana gate, refresh `XPValue` |
| effect list and stat recompute | `pkg/sim/spell.go` `applyPointEffect`; `pkg/sim/savedspellgraph.go` `applyFrozenPoint`; `pkg/sim/effect.go` `applyEffectDeltaMode` | treat `EffectCharges` as untimed in live and saved paths; add `EffectBody..EffectSpirit` and byte wrap, clamped through `rules.StatClamp` |
| worn mana | `pkg/sim/item.go` `applyEquipmentItemState` | the kind-9 gain keeps its pool gate and stops at `MaxMana` (`DIV-5611`) |
| profile data | `pkg/sim/gameprofile.go` `newGameProfile`; `pkg/sim/skill.go` `secondGameSkillAward` | set `attachAward: false` for second game |

## Proof

| test | rules |
|---|---|
| `TestBookCastManaFollowsMageBitNotManaPoolInBothGames`, `TestCreatureBookCastPaysManaOnlyWithTheMageBit` | 1 |
| `TestBookCastAwardReadsTableManaCostNotBookCacheInBothGames` | 2 |
| `TestSecondGameStaffStoneCurseCallsNoAwardSlot`, `TestStaffStoneCurseRaisesEarthFromPseudoDamageOnly` | 3 |
| `TestHumanKillValueStaysStoredUntilItemRefreshInBothGames`, `TestHumanLoadedWithZeroKillValueDerivesItOnce`, `TestSaveWritesHumanKillValueFromCurrentState` | 4 |
| `TestItemCastEmptyOrNonSpellFirstEffectDropsItemWithoutCastingInBothGames`, `TestUseScrollOnNonScrollItemConsumesNothing` | 5 |
| `TestChargesOnlyPotionAppliesOnceAndDeletesItemInBothGames` | 6 |
| `TestChargesOnlyStatSpellRepeatsUnrecordedAndRecomputeBoundsInBothGames`, `TestChargesOnlyStatPotionClampsThroughTheDeriveCeiling` | 7 |
| `TestManaPotionRestoresLivingFighterManaWithoutMageGateInBothGames`, `TestWornKindNineManaItemNeedsAPoolAndStopsAtTheMaximum` | 8 |

Release tests: `TestReleaseOriginalMissionBooks*`, `TestReleaseScrollCurrentSAV*` (EN and RU).

## Open debt

- `DIV-5602`, `DIV-5610`: unread EN/server award bodies, saved `+0x0c` across LOAD, column getter.
- `DIV-5603`: unread Stone Curse callees, EN/server.
- `DIV-5604`, `DIV-5605`: unread `+0x1c` sites, LOAD recompute, the LOAD default for a stored 0.
- `DIV-5606`, `DIV-5607`: pack state after an empty or non-41 item cast.
- `DIV-5608`, `DIV-5609`, `DIV-5213`: charges-only Effect class, recompute, EN bodies.
- `DIV-5611`: worn kind-9 mana item, no claim for a fighter.
