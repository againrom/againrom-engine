# A weapon for the chosen enemy

## Result

A fighter carrying a sword can draw a bow when ordered to attack a flyer.
The mod sees which enemy the player chose even when another stands closer.
The fighter finishes a blow already under way before changing weapons for the next enemy.

## Authority

- Owner request q-wishes4 and DIV-7897 permit a mod to choose a weapon set for the ordered enemy.

## Rules

1. A fighter can take a usable set before the weapon in hand would cost him a visible hostile target.
2. The rule sees the enemy, distance, reach and permission to strike with each set.
3. Group orders and automatic choices can reach a victim with the other set. A pass keeps the ordinary choice.
4. A new swing or a stalled pursuit can ask again. A manual switch wins the step. No fighter is asked twice in one step.
5. The queued enemy survives a save and a join. Only the hands at transfer decide the next blow.
6. Every attacking fighter gets a call. At most four idle fighters get a call per step.
7. With no listener the world keeps its ordinary hash.
8. The game reports when the chosen set cannot hit the enemy.
9. Any visible caster counts. Above 8,192 units only the named enemy counts and idle searches stop.
10. The game refuses an automatic switch that would bring the fighter down.
11. Stone Curse, casting a spell or reading a scroll delays the choice.

## Code

| kind | its one builder | change |
|---|---|---|
| weapon decision | `pkg/modrt/events.go` weaponFields | phase, hands and target facts |
| weapon stats | `pkg/game/rearm.go` deriveSheet | project native combat before a take |
| set switch | `pkg/sim/handsets.go` takeHandSet | validate the equipped copy |
| enemy choice | `pkg/sim/targetchoice.go` chooseTarget | rank a possible switch with the same keys |
| reach | `pkg/sim/engage.go` candidateCostWithin | score each reach with the game profile |
| flyer refusal | `pkg/sim/combat.go` refusesFlyerWeapon | share the blow check with the rule |
| queued enemy | `pkg/sim/pendingattack.go` takePendingAttack | decide on transfer |

## Proof

| test | rules |
|---|---|
| `TestWeaponChoiceForAnOrderedFlyer` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 11 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 2 |
| `TestHandSetRuleTakesTurnsAndYieldsToOrders` | 4, 6, 10 |
| `TestHandSetsSwitchSaveAndMatchOnTwoMachines` | 4, 5 |
| `TestReleaseHandsExampleInTheFirstMission` | 1, 2, 5 |
| `TestHashIsPinned` | 7 |

Release tests at the release include `TestReleaseHandsExampleInTheFirstMission` in both games.

## Open debt

none
