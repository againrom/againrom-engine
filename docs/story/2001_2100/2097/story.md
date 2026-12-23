# Two effects of one spell on one unit, and four rules of casts

## Result

A save of the original can hold two effects of one spell on one unit; now both act, and each ends at its own time.
Our own saves keep both. In play a repeated cast still refreshes the effect and never adds a second one.
A kill by a standing area spell counts for its caster after a loaded game too.
A Teleport scroll used on a place now obeys the rune, as the book does.
A mod's weapon lays the area its spell has, and a loaded spell marks a unit without an owner.

## Authority

- `MAGIC-CONSUME-144`, `MAGIC-ATTACH-016`: a LOAD keeps each effect's counter; play refreshes the held effect.
- DIV-1107: several effects of one spell run; an effect of an unread kind and a shared one do not.
- DIV-7255: after the first of two effects ends, the unit still counts as under the spell.
- Owner decision in DIV-1132: a kill by an effect that crossed a LOAD counts for its caster.
- `R2-ENGINE-5799`, `R2-ENGINE-5615`: the rune test stands in the apply of the spell and names no way of casting.
- `R2-ENGINE-1569`: a book, a staff and a scroll reach the same apply.

## Rules

1. When a save holds several effects of one spell on a unit, all run in the file's order, each by its own counter.
2. When such a unit is saved and loaded, by SAV or by the World's bytes, the same effects stand with the same counters.
3. When the spell is cast again on such a unit, the first effect is refreshed and no effect is added.
4. When an older save of ours names a caster for one of the two only, it loads and the other has no caster.
5. When a stored area effect knows its caster, its victim's kill counts for him; with no caster it counts for nobody.
6. When the carrier of a rune uses a Teleport scroll on a cell, he stays where he is and the scroll is spent.
7. When a weapon's spell is row 14 with an area, the weapon lays the area and fires no rays.
8. When a stored point effect meets a target without an owner, it marks him and attaches nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| list of actor effects | `effectIndex`, `insertAttached` in `pkg/sim/effect.go` | several records of one spell, in order |
| World byte form | `formWrappers` in `pkg/sim/formwrapper.go` | version 170, the effects past the first |
| actor effects of a SAV | `projectSavedActorEffects` in `pkg/game/savactoreffects.go` | key of actor, spell and number |
| landing of an area | `applyAreaCells` | the stored effect calls `areaAttribution` |
| landing of a stored point | `applyFrozenPoint` | the mark on a target without an owner |
| landing of a weapon's spell | `weaponSpellApply` | an area goes to `landCast` |
| release of a scroll | `releaseScroll` | the cell form asks `runeStopsCast` |

## Proof

| test | rules |
|---|---|
| `TestTwoSavedEffectsOfOneSpellBothRunAndSave` | 1, 2, 3, 4 |
| `TestStoredScrollAndWeaponCastsKeepTheRulesOfADirectCast` | 5, 6, 7, 8 |

## Open debt

- No save of the original with such a pair is at hand; the test builds one.
- Row 14 with an area: a weapon lays the area alone, a scroll at a unit sends the rays alone, the book does both.
