# A fight's first blow lands one update later, as in the original

## Result

In both games a unit that starts a swing now lands its first blow one update later than before. The cycle after the
first blow keeps its length. A charge of zero lasts 256 updates in the first game too, as it already did in the second.
Fights, heals and casts that begin from a finished swing move with the blow. The no-strike paths, the group pass load
order and the shot release update stay as before, each named in the divergence ledger.

## Authority

- Owner: «еще пачка правок исследований и реализации».
- Claims AI-982 (first game) and R2-ENGINE-2193 (second game): the counter loads on the swing start and its first
  decrement comes with the next update. HERO-CADENCE-112 for the cycle length.
- DIV-5562 (narrowed) and DIV-5135 (charge byte of zero).

## Rules

1. An attack order given next to its victim with charge C lands the first blow C updates after the load update.
2. The next blow follows after the charge, the relax, the jitter and two updates, as before.
3. A charge of zero lasts 256 updates in both games, from one rule with the count as data.
4. A heal or cast behind a finished swing starts on the second boundary update, where the next swing loads.
5. A saved fight saves and loads whole at any update of the cycle.
6. A pickup given behind a cycle ends the attack when the cycle ends, at any update of the cycle.
7. An imported order's progress byte settles to zero between the cycles of a continuous fight.

## Code

| kind | its one builder | change |
|---|---|---|
| attack charge phase | `advanceAttack` in `pkg/sim/combat.go` | the load update pays no decrement |
| charge of zero | `chargeZeroTicks` in `pkg/sim/combat.go` | one count for both games; the profile rule is gone |
| ready-start tests | `atLoadTurn` in `pkg/sim/pendingorder.go` | cast, order, pending-attack, escort, progress byte |

## Proof

| test | rules |
|---|---|
| `TestFirstBlowLandsChargeUpdatesAfterLoad` | 1 |
| `TestBlowPeriodStaysChargeRelaxJitterAndTwo` | 2 |
| `TestChargeZeroWrapsToTwoHundredFiftySixInBothGames` | 3 |
| `TestAnArmedHealWaitsForTheRunningStrikeAndEntersAtItsExit` | 4 |
| `TestArmedHealAfterAMidStrikeSAVEBeginsOnTheSameTick` | 4, 5 |
| `TestSecondGameVictimListCrossesSaveAndColdLoad` | 5 |
| `TestPickupBehindACycleEndsTheAttack`, `TestPickupOfAVanishedSackLeavesNoAttack` | 6 |
| `TestImportedProgressByteSettlesBetweenCycles` | 7 |

Goldens moved: all by the first blow one update later, and the first game's by the charge of zero lasting 256 updates
too (castrequest, gameprofile, groupwords, release digest, order admission, auto-choice sight). The first-game cast
request records `creature-held-by-strike` and `creature-miss-in-recovery` lost their relax and strike lines under that
wrap; their fixture creature now has a charge of 12, so the records cover a completed strike again.

Release tests at the release: none.

## Open debt

- The no-strike paths, the group pass load order and the shot release, which is one update after `SAV-1157`'s
  value: DIV-5562 stays open, narrowed.
- On the tick an attacker's order still points at a decayed corpse, a save is refused with "malformed tactical
  continuation" (`pkg/game/tacticalbinary.go:89`). Main has it too; the shifted timing moves the tick. No row yet.
