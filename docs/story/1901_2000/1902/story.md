# Second-game scrolls read in a row, the computer mage's yield, hurt casters among the dead, and the element after LOAD

## Result

In the second game a scroll read before the first scroll's cast starts takes its place, and the first scroll is gone.
A scroll read while a scroll cast winds up is cast after it and costs its mana; one read after the release costs
nothing. A computer mage that yields its turn draws once more before it attacks, as the original does. A hurt
second-game unit with only dead enemies near no longer flees or teleports and may heal. A worn element is kept
through SAVE and LOAD unchanged.

## Authority

- `R2-ENGINE-3587` (High for the sequences; Medium for the charge, one event): DIV-5014 narrowed.
- `R2-ENGINE-3588` (High for the runs; Medium for Effects set by writes): LOAD settled; DIV-5067 narrowed.
- `R2-ENGINE-3585` (High per level; Medium in melee reach): nested level built; new row DIV-6158 for its Unknown.
- `R2-ENGINE-3586` (High for the calls; Medium that the dead are absent from the list), `R2-ENGINE-2969`:
  DIV-5017 and DIV-5016 narrowed. Amended claims 651, 1244, 1246, 1440, 1120, 2695, 2690, 2691, 3001, 3424,
  3429, 3569, 2976, 3571, 2975, 1261: no further change.
- Evidence and fail-on-base lines: `review/story1902-rom2-open-four/RESULT.md`.

## Rules

1. When a second-game reader reads a scroll before its scroll cast starts, that cast is replaced and its scroll lost.
2. When a second-game reader reads a scroll during a started scroll cast, the release spends it and its cast pays mana.
3. When a second-game reader reads a scroll during a recovery, it casts after the recovery and pays nothing.
4. When a second-game computer mage's Mind draw yields, a nested planner level draws and the attack order stands.
5. When a second-game unit is hurt with only dead hostiles in its flee or back-off square, neither test passes.
6. When a hero is saved and loaded, the worn element and the modifier slot come back as saved, no item applied again.

## Code

| kind | its one builder | change |
|---|---|---|
| scroll read | `pkg/sim/usescroll.go:131` `beginScroll` | profile `scrollReplacesUnstarted` drops an unstarted cast |
| cast in flight | `pkg/sim/usescroll.go:365` `stepScrollCasts` | second-game profile takes `scrollPointer` |
| game rules | `pkg/sim/gameprofile.go:374` `newGameProfile` | second-game scroll flags, `withdrawCount` |
| computer mage planner | `pkg/sim/creaturecast.go:213` `creatureEngageCast` | `creatureSlotDraw`, `plannerLevelDraws` |
| offensive choice | `pkg/sim/engage.go:191` `offensiveChoice` | draw split from `mageEngageCast`; `yieldNests` |
| flee check | `pkg/sim/withdraw.go:73` `withdrawalArm` | `withdrawTestCounts` over the row `withdrawCounts` |
| worn element, LOAD | `pkg/game/rearm.go:25` `installCharacterDerivations` | unchanged |

## Proof

| test | rules |
|---|---|
| `TestScrollReadBeforeTheCastStartsReplacesIt` | 1 |
| `TestScrollQueueTwoTeleportsBothCast`, `TestScrollQueueThirdReplacesWaitingAndSaves` | 2 |
| `TestScrollQueueWaitsBehindRecovery` | 3 |
| `TestAHighMindMageHandsThreeInTenEngagesBack` | 4 |
| `TestSecondWithdrawalListAsksTheGroupToDetect` | 5 |
| `TestNativeItemHistoryRearmOrdinarySaveAndByteEdits` | 6 |

Release tests at the release: none.

## Open debt

- Second-game reads at an earlier wind-up tick, two reads in one wind-up and a read during a book cast (DIV-5014).
- What a mage does after the outer store over a nested level's prepared cast (DIV-6158).
- The worn element across equip changes in play waits for an owner decision (DIV-5067).
