# Both games follow the five combat answers

## Result

In both games a blow now measures a target caught between two tiles where it stands, and an invisible attacker keeps
its invisibility until its swing starts. A defence or absorption set by a script is a signed number, so a negative
absorption adds to a blow. A fallen unit's defence halves toward zero and doubles on its rising. The main character's
body is written at -50 health when its fall ends and shows its fourth corpse stage at once.

## Authority

- Owner: «затем такие исследования и добавки», five questions.
- Claims AI-997, AI-998, AI-999, AI-1000, AI-1001 (first game) and R2-ENGINE-2210 to R2-ENGINE-2214 (second game).
- DIV-5582 to DIV-5586: the parts the claims leave Unknown.

## Rules

1. A blow lands when the weapon reach is at least the distance of the two bodies' fine points.
2. A swing start on a unit victim ends the attacker's invisibility on the next update, before the blow.
3. An invisible attacker walking to its victim stays invisible.
4. A script stores the low 16 bits of a defence or absorption, and the hit routine reads them signed.
5. Absorption comes off a physical part above zero only.
6. A fall halves defence toward zero; a revival doubles it in 16 bits.
7. The main character's body is written at -50 at its teardown and holds stage 4 at once.

## Code

| kind | its one builder | change |
|---|---|---|
| strike reach test | `blowInReach` in `pkg/sim/combat.go` | fine points of both bodies |
| effect removal on attack | `endHidingNextUpdate` in `pkg/sim/effect.go` | swing start and cast start share it |
| hit routine | `resolveBlow` in `pkg/sim/combat.go` | one absorption gate for both games |
| unit property script | `setUnitProperty` in `pkg/sim/script.go` | signed 16-bit words |
| fall and revival | `halvedDefence`, `doubledDefence` | every fall and revival site uses them |
| corpse stages | `writeMainCorpseHealth` in `pkg/sim/decaypass.go` | the -50 store before the ladder |

## Proof

| test | rules |
|---|---|
| `TestBlowReachReadsTheFinePointOfAWalkingTarget` | 1 |
| `TestSwingStartEndsInvisibilityOnTheNextUpdate` | 2 |
| `TestInvisibleAttackerKeepsItWhileApproaching` | 3 |
| `TestScriptDefenceAndAbsorptionAreSignedWords` | 4 |
| `TestAbsorptionComesOffOnlyAPositivePhysicalPart` | 5 |
| `TestFallHalvesDefenceTowardZeroAndRevivalDoublesIt`, `TestDefenceDoublingWrapsAtSixteenBits` | 6 |
| `TestMainCharacterCorpseStartsAtMinusFifty` | 7 |

Moved tests: the first game's absorption draw case (no absorption on an empty part) and the approach invisibility test.

Release tests at the release: none.

## Open debt

- DIV-5582 to DIV-5586 stay open; the fall countdown by class is not changed here.
