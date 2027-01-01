# Scripts hurt units and cast spells

## Result

A mod can take health from a unit and can cast a spell, and a unit can die of both.
The death is the kill of whoever the mod names, with the usual loot, gold, count and tasks.
A spell flies, burns and poisons as one of a mage does, without mana and book, and a save keeps it.
Two small mods show it: a silver ring hurts the enemies beside its bearer, and a dying orc leaves a Fire Ball.

## Authority

- Owner: a script can hurt and kill and can cast. What a script causes wakes no event except a death.
- Owner: a script call has one name and form and works alike anywhere. Commands are explicit, and each acts at once.

## Rules

1. `deal_damage(unit, amount, source, kind)` works in any event of a mission and in a press on a map, in both games.
2. It returns the health taken. `amount` is 1 to 32767. Armour stops none of it, the protection from `kind` its percent.
3. The harm of a script and of a spell is one function: ask the mods, take the health, report, fall.
4. `on_before_damage` is asked with cause `script` and may change the harm. `on_damage` and `on_spell_hit` are not told.
5. A unit left without health falls at his own next place in the walk. What he was doing then does nothing more.
6. The death is the kill of `source`, else of who struck last. A source who has left the map has no kill.
7. Each death of a chain is told once, after the one before has ended. A unit made undying stands.
8. One who has fallen, has no health, was removed or is off the map is refused with `unit`.
9. In a press so is a unit of another person, one the player does not see, and a source that is not his.
10. A refusal leaves the World as it was. In a town the reason is `map`.
11. A SAVE between the harm and the fall plays on as the game without it does, and two machines stay equal.
12. `cast_spell(source, spell, target, power)` works in the same places. Its spell waits and lands as those of the map.
13. A unit as source sends it as the spell of a weapon is sent: no mana, book, turn or order. Without `power` it is 99.
14. A source or target that leaves the map before it lands: the spell is nobody's, or is lost.
15. A spell that needs a unit, and a unit it does nothing to, is refused with `target`, a cell off the map with `cell`.
16. 16 spells in a step, and 256 that wait, fly or stand as an area, are the most. The next is refused with `limit`.
17. Teleport, Control Spirit, Summon and Fire Sacrifice are errors, as is a spell the game does not have.
18. The mark of a script goes from the spell to its flight, area and lasting effect, which keeps that of its last cast.
19. That harm and a healing give no experience. The kill gives the source the usual one.
20. SAVE form 184 and the rows beside an original file keep mark and source. Without such a spell no byte changes.
21. The check names the call where it does not run, a wrong number, an unknown word and a missing spell.
22. `thorn-ring` takes 2 health from each enemy beside its bearer each fifth second. `burster` casts where an orc died.

## Code

| kind | its one builder | change |
|---|---|---|
| harm of a spell and of a script | `pkg/sim/unitharm.go` hurt | Cut out of applySpellDamage |
| harm by a script | `pkg/sim/unitharm.go` DealDamage | New |
| spell by a script | `pkg/sim/unitcast.go` CastSpell | New: refusals, limits, a row in the list of the map's casts |
| landing of a pending cast | `pkg/sim/scriptcast.go` resolveScriptCast | A unit may be its source |
| harm of a script as the scripts see it | `pkg/sim/unitcast.go` quietly | New scope at landing and pulse |
| marks in a SAVE | `pkg/sim/unitcast.go` scriptMarkRows | New section |
| what the scripts are told of a loss | `pkg/sim/stepfacts.go` lossCause | New cause `script`, asked about and not told |
| calls, places and arguments | `pkg/modrt/callplaces.go`, `pkg/modrt/callargs.go` | Rows `deal_damage` and `cast_spell` |

## Proof

| test | rules |
|---|---|
| `TestScriptsFellUnitsInEveryEvent` | 1, 4, 5, 6, 8, 11 |
| `TestTheHarmOfAScript` | 2, 4, 6, 7, 8, 9, 10 |
| `TestASpellOfAScriptOutlivesASave` | 4, 12, 18, 19, 20 |
| `TestWhatTheSpellOfAScriptReaches` | 6, 10, 13, 14, 15, 16, 17 |
| `TestAModsLastingAreaWithoutACellLayerSurvivesSaveAndLoad` | 18, 20 |
| `TestTwoMachinesKeepTheSecondsOfAMission` | 11, 22 |
| `TestEventCallsReachTheWorld` | 2, 6, 8, 12, 15, 16, 17, 22 |
| `TestTownCommandsStopAtTheFailingLine` | 10 |
| `TestScriptCheckNamesCallsSettingsAndMemory`, `TestCallArguments` | 21 |
| the tests of spells that stood before | 3, 12 |

Release tests at the release: none.

## Open debt

- No test asserts that a mage gets no experience for a kill by `deal_damage`. It is as any kill without a spell.
