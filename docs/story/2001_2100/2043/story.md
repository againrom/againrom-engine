# The first game's structures cast the spells their map gives them

## Result

In the first game a tower or another building that the map gives a spell now casts it.
It strikes about once a second while an enemy stands near, and it stops when the building is destroyed.
A building with a helpful spell casts it on its own side and on neutrals.
Campaign missions 90, 120, 140 and 150 have such buildings, and so do several standalone maps.
After a saved game is loaded they go on casting, as in the second game. In the original of the first they cast no more.

## Authority

- Owner: the divergence ledger epic, «Эпик: разбор журнала отличий». The engine is the original.
- AI-1578 (High / Medium): the side. AI-1579 (High / Medium): the pace, the order and the draws.
- AI-1580 (High / Medium): the candidates. AI-1581 (High / Medium): no script action adds or removes a caster.
- MAGIC-862, MAGIC-863 (High / Medium): the power, no mana, the installed records.
- ANIM-491 (High / Medium): the shot and its sound.
- UNIT-615 (outcome Medium), UNIT-616 (High / Medium): the state after a LOAD, and what ends the casting.
- Owner, on rule 9: «Пусть стреляют» (let them shoot). DIV-8078 holds the difference.
- SAV-1860, SAV-1439, ALM-362, ALM-T9CAST-333: the list, its records and their fields.
- DIV-940 closes. DIV-6833 to DIV-6836 hold what differs or rests on a Medium clause.

## Rules

1. A harmful spell goes at units the building's owner at the map start holds hostile, a Defensive one at the others.
2. A unit counts when the larger of its two cell distances from the record's cell is within the range byte.
3. A fallen body counts until its teardown. An invisible unit does not.
4. The pass runs once in 16 ticks, after the groups. Each record casts in it when it has a candidate.
5. Each record takes one target draw per pass, with no candidate too, and each cast one more for the facing.
6. Records go in map order and candidates in world list order. A cast lands on the tick after the pass.
7. The power is the record's, at most 100. No mana is paid.
8. A hit that takes a building's last health ends its records. Health set by a script does not.
9. A SAVE keeps the list of casters and its LOAD takes it. Without the list the map gives it, for standing buildings.
10. A flying spell starts at the centre of the record's cell with one cast sound. Other spells play no cast sound.
11. A Prismatic Spray hits its one target and a Control Spirit does nothing. Neither ends the program.
12. The second game's casting buildings are unchanged.
13. Rule 10 is settled at the pass: a building destroyed before the landing keeps its shot, over a SAVE too.

## Code

| kind | its one builder | change |
|---|---|---|
| Casting structure | `pkg/sim/buildingcaster.go` | The rule is a row of the game profile; the first game has one. |
| World step | `tickClocks`, `pkg/sim/sessionclock.go` | The first game's pass phase makes the picks; the step queues them. |
| Pending cast | `scriptCast` | It carries whether it announces itself, in the World's form and in a SAVE; its event names the target. |
| Flying record | `produceScriptCast` | A building's Fire Arrow and Fire Ball build one. |
| Cast sound | `observeScriptCasts` | A silent cast asks for none. |
| Caster list over SAVE and LOAD | `pkg/game/buildingcasterdocument.go` | Both games keep the list; a file without one takes the map's for the buildings that stand. |

## Proof

| test | rules |
|---|---|
| `TestBuildingCasterFirstGameDrawsAndCandidates` | 1, 3, 5, 6, 7 |
| `TestBuildingCasterReachIsTheRecordSquare` | 2 |
| `TestBuildingCasterFirstGameStepAndRelease` | 4, 6, 8, 13 |
| `TestApplyOriginalBuildingCastersRules`, `TestReleaseCastingTowersGoOnAfterLOAD` | 9 |
| `TestBuildingCastShotStartsAtTheRecordCell` | 10 |
| `TestSprayCastByATemporaryCasterHitsThePrimaryAlone` | 11 |
| `TestBuildingCasterStepQueuesOnTheTurnPhaseOnly`, `TestBuildingCasterSkipsTheExcludedEffect` | 12 |

The Control Spirit part of rule 11 was seen on the English `Cross.ALM` in a run that is not a committed test.

Release tests at the release: `TestReleaseActionCadenceUsesShippedHumanoidWeaponAndSpellInputs`,
`TestReleaseDeadHiddenActorStaysDeadAcrossSaveLoad`, `TestReleaseKilledActorsStayDeadThroughRepeatedSaveLoad`,
`TestReleaseDeadActorWithAttachedEffectStaysDeadAcrossSaveLoad`,
`TestReleaseALargeAICreaturesFarSearchSpendsTheNxNArm`, `TestReleaseSecondMissionTowersCastAtTheParty`.
The campaign scenarios of missions 90, 120, 140 and 150 also run these buildings.

## Open debt

- DIV-6834: the damage of a structure's Fire Sacrifice.
- DIV-6835 (kept by the owner): the shot is shown one tick after the original's.
- DIV-6836: a trap's and a script's Fire Arrow and Fire Ball are not seen in flight.
