# A flying spell with effect speed 0 does not fire

## Result

A mod can give a flying spell an effect speed of 0. The original game divides by that speed and faults. The player
now sees the cast refused in both games: no mana is spent, nothing is launched and the game keeps running. Shipped
spells have speeds from 60 to 384 and are unchanged.

## Authority

- Owner: board answer to epic 134 question 125, «Заклинание не срабатывает».
- R2-ENGINE-1567, R2-ENGINE-1568: the cast routine and the projectile constructor divide by the speed with no zero test.
- R2-ASSET-333: no shipped projectile row has speed 0.
- DIV-6549: the original faults; this build refuses the cast.

## Rules

1. When a projectile spell's effect speed is 0, a commanded cast is refused and no mana is spent, in either game.
2. When it is 0, a direct cast launches nothing and pays nothing, in either game.
3. When the speed is above 0, the cast pays and launches as before.

## Code

| kind | its one builder | change |
|---|---|---|
| castability test | `pkg/sim/spell.go` spellApplicable | the one check: refuses a zero-speed flight for the book, scroll, wand, weapon spell, AI choice and admissions, before payment or scroll use |
| script cast | `pkg/sim/scriptcast.go` landPointCast, landAreaCast | ask the same predicate; they do not ask spellApplicable |

## Proof

| test | rules |
|---|---|
| `TestFlyingSpellWithZeroEffectSpeedIsRefusedBeforePayment` | 1, 2, 3 |

Release tests at the release: none.

## Open debt

- A run of the original with a modded speed-0 row (DIV-6549 revisit). The script routes carry the same
  predicate but have no test of their own.
