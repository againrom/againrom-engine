# Each Heal decision of both games tests mana as its original does

## Result

A computer mage heals with more than ten mana in both games, also when a loaded save gives its player a healing
percentage. A Heal it chose and cannot pay for ends its attempt instead of turning into another spell. The human healing
percentage and the healing escort of the first game compare mana as the original does. With the installed spell tables a
new mission of either game plays as before.

## Authority

- Owner: «Как рекомендуешь» (card `q-fold-heal-floor`): no one procedure, so each decider takes its own original test.
- First game: `AI-962` to `AI-969`, `AI-785`, `AI-786`, `MAGIC-340`, `HERO-MP-006`, `UNIT-DERIVE-003`, `SAV-666`.
- Second game: `R2-ENGINE-2040` to `R2-ENGINE-2043`, `R2-ENGINE-1200`, `R2-ENGINE-1244`.
- Divergences: `DIV-5719` and `DIV-5720` open; `DIV-2600`, `DIV-4435`, `DIV-4630`, `DIV-1303`, `DIV-007` narrowed or
  annotated; `DIV-5721` to `DIV-5726` unused and returned.

## Rules

1. A computer mage's Heal decision needs a signed 16-bit mana above 10, in both games.
2. It asks no cost; a Heal above the mana ends the attempt with no cast and no draw.
3. A drawn unit the support choice would heal asks no cost either.
4. It reads no healing percentage of its Player.
5. A participant's Heal under a percentage needs a nonzero mana above the floor, both signed 16-bit.
6. A defending escort heals any wound on a zero floor, else below half health, and needs a floor under maximum mana + 3.
7. Its Heal needs a cost at most its mana; floor, maximum mana, cost and mana are signed 16-bit.
8. Without a percentage the first game's floor is 95 percent of maximum mana; the second game's stays a quarter.
9. The second game's human support needs mana of at least 5 and of at least the cost, signed 16-bit.

## Code

| kind | its one builder | change |
|---|---|---|
| signed mana compare | `pkg/sim/autohealing.go` `manaWordCovers` | new; threshold, floor and cost are its operands |
| mana floor product | `pkg/sim/autohealing.go` `manaFloorWord` | new; derive, handover and healers call it |
| unit floor word | `pkg/sim/autohealing.go` `manaFloor` | new; the absent percentage is profile data |
| computer and human support | `pkg/sim/autocastsetting.go` `supportCast` | `freeHeal` in the policy |
| participant heal | `pkg/sim/autohealing.go` `globalHealAllowed` | compares words |
| escort heal | `pkg/sim/escort.go` `escortHeal` | floor word, disjoint conditions |
| automatic order | `pkg/sim/spell.go` `autoCastOrder` | no percentage for a computer mage |

## Proof

| test | rules |
|---|---|
| `TestComputerHealReadsTheSignedManaWord` | 1 |
| `TestComputerHealAsksNoCost` | 2 |
| `TestComputerDrawnHealAsksNoCost` | 3 |
| `TestComputerMageReadsNoHealPercentage` | 1, 4 |
| `TestParticipantHealComparesSignedWords` | 5 |
| `TestEscortHealComparesSignedWords` | 6, 7 |
| `TestEscortHealFloorWithoutAPercentage` | 8 |
| `TestSecondGameHumanHealReadsTheSignedManaWord` | 9 |

Moved golden: `castrequest.txt` `escort-heal-waits`, both games: its computer mage at mana 10 no longer heals by
percentage.

Release tests at the release: the automatic healing and escort continuation release witnesses.

## Open debt

- No claim reaches: the armed heal (`DIV-3561`), the participant's quarter without a percentage (`DIV-1303`), slot 0,
  the second game's escort and unarmed heal (`DIV-4435`), the first game's automatic level (`DIV-3006`).
- The passes after a refused Heal: `DIV-5719`. A book without Heal: `DIV-5720`.
