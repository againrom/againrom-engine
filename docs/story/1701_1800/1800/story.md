# A computer healer lists a wide ally once per cell, and the rest of spell choice is pinned

## Result

A computer healer now reads a wide ally as the original does: the ally stands in the healer's candidate list once
on every cell it covers inside the square. A wide ally whose near cell lies in an earlier ring is healed before a
single-cell ally beside it, and a drawn support target is weighted by cell count. This holds in both games. Which
spell a computer mage draws, where each spell is aimed, how an area spell starts and when a unit without mana
regenerates already matched the research; those rules now have tests, and every open part is in the ledger.

## Authority

- Owner: one order, group and AI machine per game through one builder per kind; every row built or in the ledger.
- `AI-697` (High / Medium), `AI-336` (High): first game, the list holds a ground unit once per footprint cell, in rings.
- `R2-ENGINE-1188`, `R2-ENGINE-1245` (High / Medium), `R2-ENGINE-1530` (Medium): second game, the same area list.
- `AI-554`, `MAGIC-AI-012` (High / Medium), `R2-ENGINE-1490` (High / Medium): the draw, the Mind hand-back, the aims.
- `R2-ENGINE-653` (High / Medium), `R2-ENGINE-2004`, `R2-ENGINE-2005` (Medium): second game aims by id and apply shape.
- `R2-ENGINE-2006` (High / Medium): no mana pool where mana regeneration is 0. `AI-922` (Medium): first stage delay.
- DIV-5373 to DIV-5377 written, DIV-5378 to DIV-5382 unused. DIV-029, DIV-3267, DIV-4671 narrowed. DIV-575 stands.

## Rules

1. First game High / Medium, second game Medium: a Heal list holds a ground unit once per footprint cell in the square.
2. First game High, second game Medium: the list runs the caster's cell, then each ring; Heal goes to the first wounded.
3. Both games, High / Medium: above Mind 59 a 30 in 100 draw hands the pass back; else a uniform draw of known ids.
4. Second game, High / Medium: each id is aimed by its table cell; area shapes take a cell, Drain Life the unit.
5. Second game, High: a unit built from a row with mana regeneration 0 has no mana and gains none.
6. First game, Medium: an area spell's first stage paints one area update after it lands.

## Code

| kind | its one builder | change |
|---|---|---|
| Heal candidate list | `pkg/sim/autocastsetting.go` areaListOrder | one entry per footprint cell in the square |
| computer mage draw | `pkg/sim/engage.go` mageEngageCast | unchanged, matches the claims |
| creature and second game aim | `pkg/sim/creaturecast.go` creatureAimProfile | unchanged, matches the claims |
| regeneration | `pkg/sim/regen.go` regenerate | unchanged, matches the claims |
| area first stage | `pkg/sim/areaarms.go` areaArms | unchanged, matches the claims |

## Proof

| test | rules |
|---|---|
| `TestComputerHealListHoldsAWideAllyOncePerCellInTheSquare` | 1, 2 |
| `TestComputerHealGoesToTheWideAllyWhoseCellComesFirst` | 1, 2 |
| `TestFirstGameComputerHealKeepsNoReserveAndTakesTheAreaListOrder` | 2 |
| `TestAHighMindMageHandsThreeInTenEngagesBack` | 3 |
| `TestACreatureAimsEachDrawnSpellAtItsArm` | 4 |
| `TestSecondGameAimTableFollowsTheApplyShapes` | 4 |
| `TestSecondGameZeroManaRegenerationUnitKeepsNoPool` | 5 |
| `TestFirstStagedAreaFirstStageWaitsForTheNextAreaPass` | 6 |

Release tests at the release: none.

## Open debt

- DIV-5373: the second game's command byte. DIV-5374: a hero's mana divisor. DIV-5375: dead cast entries, cell word.
- DIV-5376: the first stage delay run. DIV-5377: a wide unit's entries when its placement stopped at a taken cell.
- DIV-029: a row with no effect column. DIV-3267: a step start during a wind-up. DIV-4671: the rebuilt area centre.
