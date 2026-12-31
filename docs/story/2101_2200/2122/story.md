# A mod gives a hero two sets for his hands

## Result

A hero can keep two sets for his hands and take either by a button or the weapon-swap key in either game.
The example mod lets a fighter shoot from afar and take the sword when the enemy is near.
The player fills each set in a window of the mod. A saved game and a joining player keep the sets.

## Authority

- Owner: «Делай остальны 5 для модов». The script API project is accepted, with its example of two sets.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен». Without the mod nothing changes.
- `DIV-7897` covers the sets and the rule, `DIV-7898` the recorded objects and the save.

## Rules

1. A set names the exact weapon and shield. A twin never stands in.
2. A recorded object sold, dropped or gone empties its own place. The sets go on with the hero between missions.
3. A take moves both hands in one tick or neither, through the weapon-swap plan and the usual wear checks.
4. A two-handed weapon empties the shield cell.
5. The rule asks a free living fighter with a set and a visible enemy, at most four in a tick by rotation.
6. An order of the tick, a walk, a retreat or a blow under way comes before the rule.
7. Only the owner of the hero orders a set, and only under a mod with `on_weapon`.
8. A save with a set is SAVX and resumes with the same World hash. With no set the save keeps its form.
9. Two machines that obey the same orders hold equal hashes.
10. Each row of the window records, chooses, clears and takes its set. A press can swap or take.
11. The rule drops a change after which the hero would not stand, and the trace says why. A hand may make it.
12. A Shop deal carries the marks between machines and sells the very unit the page shows.
13. A set that ends leaves no mark: twins lie in one cell again.

## Code

| kind | its one builder | change |
|---|---|---|
| order | `sim.Command` constructors, `commandKindFacts` | `HandSetOrder` with record, clear, take, swap and arrows |
| swap plan | `sim.HandStep` | the weapon-swap stages moved here and serve sets too |
| identity | `ItemInstance`, `UnitMerge`, `dealIndex`, `walkDealItems` | a mark keeps a recorded object apart, in deals and packets |
| World form | `formWrappers` | a section for the set rows and marks, written only when one exists |
| save | `currentActionData`, `exceeds` | sets in the engine part of a save |
| script | `eventSpec`, `pageCalls` | `on_weapon`, `ui.kit`, `ui.swap`, `ui.take` |
| window | `viewControls`, `cellPainter`, `ui.row` | one row of a set on the page's item cell |

## Proof

| test | rules |
|---|---|
| `TestHandSetsSwitchSaveAndMatchOnTwoMachines` | 1, 2, 3, 4, 8, 9, 12, 13 |
| `TestHandSetRuleTakesTurnsAndYieldsToOrders` | 3, 4, 5, 6, 7, 11, 13 |
| `TestScriptAndFileShareRowsAndHits` | 10 |
| `TestTheCanonicalWorldsFieldSetsArePinned` | 8 |

## Open debt

- none
