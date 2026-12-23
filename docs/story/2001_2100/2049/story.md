# A trigger undresses a unit, hands an item over and drops a pack

## Result

A map maker can now pick three more item actions in the trigger wizard, on maps of both games. One undresses a unit:
everything it wears goes into its own pack, and its doll, figure and numbers change in the same moment. One hands an
item from one unit's pack to another's; the first game used to skip it. One drops a unit's whole pack into the sack
under its feet. Undress and then give all in one trigger hand over the worn things too.

## Authority

- Owner: «раздеть отряд (при этом кукла перерисовывается и его вещи попадают в рюкзак отряда)».
- Owner: «передать вещь от одного отряда другому (тут надо подумать)».
- Owner: «выбросить вещи из инвентаря в мешок под ногами».
- `TRIG-XFERITEM-039`, `R2-ENGINE-1699`: action 11 moves one unit of an item from pack to pack.
- `TRIG-DROPALL-024`, `R2-ENGINE-1748`, `R2-ENGINE-2910`: action 20 pours the pack into the sack of the unit's cell.
- `TRIG-ACT-004`, `R2-ENGINE-2503`: an action number the original does not know does nothing.
- `ANIM-107`: a hero's class follows his worn things; `ANIM-106`: another person's figure is his kind's.
- `DIV-6908`: the undress action is this engine's own.

## Rules

1. Undress moves worn places 1 to 12 in order into the pack, as a player's unequip of each place does.
2. A creature, a dead unit and a unit with nothing worn are left as they are; a unit off the map is undressed.
3. A weapon that is part of the body stays worn.
4. An undressed unit's numbers, elemental damage among them, are those of the player's own unequip in the same tick.
5. A placed person of the hero type takes the bare body and class in the step; any other keeps his kind's figure.
6. Action 11 moves one unit of the item in both games; a giver without it, or giving to itself, changes nothing.
7. Action 20 drops the whole pack at the unit's own cell, joins a sack there and adds no gold.
8. A later action of the same trigger sees what an earlier one moved.
9. The wizard lists the three beside the give-all row in both games and reads them back after a save.
10. Undress needs an extended map; the editor refuses to write it into an original one.
11. No field is added to a save: the pack, the worn places and the sack carry the result.
12. Every machine of a network game derives the same numbers from an undress and from either player's worn-thing order.

## Code

| kind | its one builder | change |
|---|---|---|
| operation row | `pkg/scriptprofile/ops.go` | undress row; ready rows for actions 11 and 20 |
| unequip | `pkg/sim/equip.go` unequip | undress runs it for each worn place |
| script action | `pkg/sim/script.go` sharedInstantOps | action 11 shared by both games; undress |
| step report | `pkg/sim/step.go` Report | the units a script undressed |
| class rule | `pkg/sim/flightproducer.go` reclassAfterEquipment | also asked for an undress |
| numbers after a change of worn things | `pkg/game/weaponswap.go` settleWorn | one route for every unit and every machine |
| figure of a unit whose window is closed | `pkg/game/undress.go` redressPerson | the same appearance law |
| trigger trial | `pkg/game/mapinspectiontrialread.go` | lists worn places |

## Proof

| test | rules |
|---|---|
| `TestUndressActionPutsWornThingsInThePack` | 1, 2, 3, 8, 11 |
| `TestScriptUndressSettlesNumbersAndFigureOfEveryPerson` | 4, 5, 12 |
| `TestAction11MovesOneItemBetweenBags` | 6 |
| `TestInstantTwentyDropsTheWholeContainerAtTheUnitsFeet`, `TestInstantTwentyMergesIntoASackAlreadyThere` | 7 |
| `TestWizardPresetsJoinOperationRows`, `TestTriggerWizardReadsEveryCensusKindAsItsItem` | 9 |
| `TestEveryExtendedOperationIsRefusedAtTheEditThatWritesIt` | 10 |
| install witness of the review report: packs, worn places, sack, SAVE and LOAD in both games | 1, 5, 8, 11 |

Release tests at the release: none.

## Open debt

- No run undresses a unit in the middle of a strike, a shot or a cast.
