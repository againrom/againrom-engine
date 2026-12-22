# The first game follows the EXP-0708 answers on bars, aim height, protections, turn bytes, step cells and first books

## Result

The first game now draws Show Health bars on fallen units until they become bones and on
flying units at any stage, and a creature casting Acid Stream or Teleport from the map edge
wraps its target as the original does. Monster protection spells still leave live resistances
unchanged, and a negative speed still wraps without a clamp. The other answers stay in the
divergence ledger.

## Authority

- Claims UNIT-248, MAGIC-712, MAGIC-713, MOVE-321, MAGIC-714 and HERO-277 are the EXP-0708 answers.
- UNIT-248: ground bars only below corpse stage 2; flyers at any stage; hidden CUnit never.
- MAGIC-713: each resolving driver call copies target height `+0x10` into aim `+0x90`.
- MAGIC-712: no routine refolds a monster's protection modifiers after creation (Medium).
- MOVE-321: a folded negative speed's low 8 bits wrap to the turn byte, no clamp.
- MAGIC-714: the kind-9 step cell is two 8-bit adds; cell 0 with step -1 gives 255.
- HERO-277: 8 spellbook constructor sites allocate 3 on `+0x140` = 0, 3 on other tests, 2 on none.

## Rules

1. A ground unit's bar draws below corpse stage 2, a flyer's at any stage; alternate or hidden ground units draw none.
2. A kind-9 step cell adds each axis in 8 bits: cell 0 with step -1 gives 255; the 8..width-9 bounds skip it.
3. A monster's protection effect changes only its modifier words; nothing refolds them into live protection.
4. A folded negative speed keeps the word and copies its low 8 bits to the turn byte; no clamp runs.
5. A spellbook is allocated at the eight constructor sites as HERO-277 reads; the engine never allocates an absent book.
6. Projectile aim height follows the target drawable height at each driver call; the engine still lacks it.

## Code

| kind | its one builder | change |
|---|---|---|
| status bar admission | `pkg/ui/statusbar.go` statusBars | corpse stage and flying grid admission; hidden bit not carried |
| kind-9 step cell | `pkg/sim/creaturecast.go` creatureStepCell | first game bytes wrap |
| divergence row | `docs/divergences/*.md` by subsystem | DIV-2574, DIV-5594, DIV-5229 closed; DIV-1728, DIV-333, DIV-3713, DIV-1659, DIV-2568, DIV-036, DIV-690 narrowed; DIV-6640 added |
| knowledge pin | `knowledge` submodule | moved to k649 |

## Proof

| test | rules |
|---|---|
| `TestHealthBarsFollowCorpseStageAndFlyingDomain` | 1 |
| `TestACreatureStepCellFollowsTheEightWayHeading` | 2 |
| `TestElementalProtectionLeavesNonHumanoidLiveResistanceUnchangedInBothGames` | 3 |
| `TestSlowOnAnOverloadedHumanClearsTheModifier` | 4 |
| `TestMageCityAbsentBookStaysAbsentThroughTrainingAndTeaching` | 5 |
| `TestAttackFacingActorSpellCentreOriginAndAim` | 6 |

Release tests at the release: none.

## Open debt

- DIV-333 keeps the hidden-unit bit and the meaning of `+0x78` open.
- DIV-6640: the second game draws Show Health bars by the first game's rule (UNIT-248), by the
  owner standing ruling; no second-game claim reads its bar pass.
- DIV-1728 (narrowed): the kind-9 step cell wraps in 8 bits; whether a cast on cell 0 stands,
  the approach to a wrapped cell and what a cast with no cell costs stay Medium (MAGIC-714).
- DIV-3713 keeps the live target height input and its World mapping open.
- DIV-1659 keeps Sight open; DIV-2568, DIV-036 and DIV-690 keep their trigger, reversal and lifecycle.
