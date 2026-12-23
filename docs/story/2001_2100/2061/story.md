# A person on a first-game map is as tough as the map says, until his first recount

## Result

A unit now starts with the defence, absorption, skills and protections its map gives it, also when it is placed by
name. A person's usual numbers return at the first spell, potion or change of weapon; a creature keeps the map's.
The lord of mission 151 starts with his absorption and protections, and the first Stone Curse on him lasts a moment.
Two people of mission 41 no longer keep the skills of the map for the whole mission. A saved game holds all of this.

## Authority

- `UNIT-321`: the map's bytes are stored for every placement; a Human loses them at his next derive, a creature never.
- `UNIT-351`, `UNIT-352`: what derives a Human again, and that an experience award restores the skills alone.
- `UNIT-389`, `MAGIC-482`, `MAGIC-483`: a spell's length is computed when it is cast, the derive comes at its delivery.
- `UNIT-PLACEFRONTIER-099`: a weapon the map puts in his hand derives him before the first moment of play.
- `R2-ENGINE-2281`, `R2-ENGINE-2917`: a second-game map record holds no such value; only first-game maps have the case.
- `DIV-3580` and `DIV-7047` are closed, `DIV-7048` is open.

## Rules

1. When a map gives defence, absorption, skills or protections to a unit placed by name, the unit starts with them.
2. When the first effect is delivered to a placed person, his usual numbers return, and the effect works on those.
3. When that effect is Stone Curse, its length is counted from the map's Earth protection.
4. When a script casts several spells at once, each length is counted before the first of them is delivered.
5. When a load that changes his pace or a revive comes first, his usual numbers return as well.
6. When the map itself puts a weapon in his hand, he starts with his usual numbers; a weapon in the bag changes nothing.
7. When he changes only armour that changes nothing else, the map's numbers stay and the armour adds to them.
8. When the unit is a creature, no effect takes the map's numbers away.
9. SAVE and LOAD keep the map's numbers and the usual ones that wait under them.

## Code

| kind | its one builder | change |
|---|---|---|
| placement values | `pkg/mapload/placementtail.go` withTailWords | every arm stores; a Human keeps what is replaced |
| end of the map's values | `pkg/sim/derivedwords.go` takeDerived | new; the places below ask it |
| script casts | `pkg/sim/scriptcast.go` stepScriptCasts | the protection is read before the first delivery |
| World byte form | `pkg/sim/formwrapper.go` formWrappers | one more section, written only while such values stand |
| actor values of a SAV | `pkg/sim/currentvalues.go` ActorValues | the waiting numbers; the record is written as before |
| unit settings of the editor | `pkg/game/mapinspectionunitsettings.go` meaning | the hint: a person holds the value until a recount |

The engine has no single derive of a native Human: each event recounts only what it moves. So the end is asked from
these places: the delivery of an effect, a potion, the end of a load change, a new sheet (`SetDerived`), a stock item
of the map (`ReceiveStockItem`), a revive, the return of a hero and a raised skill.

## Proof

| test | rules |
|---|---|
| `TestAPlacedHumanHoldsHisMapValuesUntilHisFirstDerive` | 2, 3, 5, 7, 8, 9 |
| `TestReleaseMapValuesLastUntilTheFirstDerive` | 1, 2, 3, 4, 8, 9 |
| `TestReleasePlacementTailWitnesses` | 1 |
| `TestReleasePlacementTailSurvivesSaveColdLoad` | 9 |
| `TestOwnedStockUsesEquipmentDispatchAfterTheRow` | 6 |

Release tests at the release: `TestReleaseMapValuesLastUntilTheFirstDerive`, `TestReleasePlacementTailWitnesses`,
`TestReleasePlacementTailSurvivesSaveColdLoad`.

## Open debt

- `DIV-7048`: armour the map puts on such a person does not add to the map's numbers.
- A potion, a change of weapon in play and a raised skill also end the numbers, and an award restores the skills alone;
  no test here. The editor's hint has a test for its words only.
- A save of an earlier version does not mark the numbers of the map, so the two people of mission 41 keep them there.
