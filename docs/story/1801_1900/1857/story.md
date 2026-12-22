# A healer on Hold Position or an attack move heals when it has nothing to fight

## Result

A healer in the player's group on Hold Position, or on an attack move while enemies are in sight, that the group
gives no enemy to fight now heals as an idle healer does: itself when hurt, else the unit idle healing ranks first
(own side before allies and neutrals, then the nearest). With nothing to heal it stands idle. An attack move that
sees no enemy walks on to its cell as before, and computer players' units are unchanged.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 10.
- `AI-1113`: under orders 3 and 5 a human participant's member with no group target gets only the heal branch
  (pending 0, or pending 8 on itself or the first damaged ally); order 5 takes the Move arm at candidate count 0.
- `AI-332`, `AI-383`, `AI-349`: both arms call `R0015` for `ord+0x20` 0 and `Player+0x28` 0; it stores 0 or 8.
- `AI-633`: `Player+0x28` per origin. `AI-789`, `AI-785`, `AI-FILTER-001`, `AI-964`: patient order, filter, gate.
- DIV-1581 and DIV-1518 narrowed; DIV-5873 opened.

## Rules

1. Under group order 3 or 5 a first-game human participant's member given no target and not walking takes the heal arm.
2. The heal arm is the idle healing arm: a mage's Heal at the patient idle healing chooses, itself when hurt first.
3. With no book, mana at or below the floor, no Heal or no hurt candidate the pending order is 0.
4. Under order 5 a group with no candidate takes the Move arm and orders no heal.
5. A computer participant's member keeps the idle turn and takes no heal from the branch.
6. A begun heal is saved as the running cast through the cast's own SAVE writer.

## Code

| kind | its one builder | change |
|---|---|---|
| member order evaluation under a group order | `pkg/sim/savedgroupsai.go` savedDecision | order 5 joins order 3's participant branch; the branch asks idleHealArm first |
| heal arm gate | `pkg/sim/autohealing.go` healArmMana, split out of globalHealAllowed | globalHealAllowed is presence plus healArmMana |
| heal arm | `pkg/sim/spell.go` idleHealArm over autoCastRule | the idle sweep's cast step moved into autoCastRule; the group branch asks idleHealArm, with the idle heal's mage test, mana gate and patient |
| computer support patient | `pkg/sim/autocastsetting.go` firstHurt | supportCast's loop moved into firstHurt, used by supportCast alone |
| pending order setter | `pkg/sim/autocastsetting.go` autoCastAt to castOrder; standDown for 0 | unchanged |
| SAV order writer | `pkg/game/savactionwire.go` running book cast projection | unchanged |

## Proof

| test | rules |
|---|---|
| `TestAParticipantMemberWithNoTargetTakesTheHealArm` | 1, 2, 3 |
| `TestTheGroupPassAndIdleHealingChooseTheSamePatient` | 2 |
| `TestOrderFiveWithNoCandidateTakesTheMoveArm` | 4 |
| `TestAComputerMemberWithNoTargetKeepsTheIdleTurn` | 5 |
| `TestCurrentCastOrderCarriesItsUnitCastFlag`, `TestParticipantHealComparesSignedWords` | 6, 3 |

Release tests at the release: `TestReleaseHoldPositionAttacksACreatureInReach`,
`TestReleaseHoldPositionStopsAChaseAndAWalk`, `TestReleaseAttackMoveWalksOnAfterTheFight`,
`TestReleaseGroupAttackKeepsAStafflessMageHealing`, `TestReleaseAutoHealing1191MenuNativeAndOriginalSave`, EN and RU.

## Open debt

- DIV-5873: a walking member, the patient order against the original's list order, the member's mage test and reserve.
- DIV-1581: the order 1, 2 and 4 arms; explicit command protection; the group scorer's targets.
