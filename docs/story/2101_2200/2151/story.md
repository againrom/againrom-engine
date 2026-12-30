# Automatic casting holds one attack or a series of support spells

## Result

In both games a mage can have several support spells on automatic casting at once, or one attacking spell.
Ctrl with a right click in the spell book adds a support spell to the series or takes it out.
A plain right click and Ctrl+A choose a single spell, as before.
The mage casts them in the order the player marked them, and the cells show it: A1, A2, A3.
The series lasts through saves, towns and missions.

## Authority

- Owner: «на автокасте может висеть ЛИБО ОДНО атакующее, ЛИБО СЕРИЯ поддерживающих»; «давай Ctrl + ПКМ».
- Owner: «порядок поддержки должен быть таким каким его выбрал игрок...»; «да, надо показывать порядок,
  но не перепутать с биндами на клавиши».
- Owner: «такое поведение я думаю можно и в базу без мода». The wish is QOL-004.
- DIV-7968 is the series. DIV-7080 divides attack from support, DIV-2949 and DIV-023 give the clicks.
- DIV-3006 is the support setting, DIV-3191 the moment of a cast, DIV-3561 healing before the strike.
- R2-ENGINE-4874 and R2-ENGINE-4706: the second game has one slot. The first game has none (DIV-040).
- R2-ENGINE-2692 and R2-ENGINE-458: the original's mage takes range and cast from the one slot.

## Rules

1. A mage has on automatic casting nothing, one attacking spell, or one or more support spells.
2. A right click on a cell, or Ctrl+A, makes that spell the only one; where it is so for all casters, it clears it.
3. Ctrl with a right click on a support spell adds it, or takes it out when all casters have it. An attack goes.
4. Ctrl with a right click on an attacking spell does what the plain right click does.
5. A series has the order of the marks. A new one goes to the end, also when it was taken out before.
6. The first spell of the series with work now and enough mana is cast. Each picks its target as when it is alone.
7. Fire Sacrifice, Control Spirit and Summon are support. Summon waits for a foe and holds up no other spell.
8. A series gives no attack range and walks the mage nowhere. Nobody casts on the move.
9. The support setting switches unmarked spells only. Unmarked support, the idle heal too, comes after marked support.
10. A mod's cast rule is asked when no marked spell can be cast now. It sees no marks, and its cast changes none.
11. A change in a pause shows at once and goes by save, load and network. An older save's spell is a series of one.
12. The series stays through town, the next mission and a companion's leave. A spell the mods remove goes alone.
13. The second game's file keeps one spell, the first of the series, in the original's slot. Ours holds them all.
14. In a series a cell shows A and its turn in the colour of the frame, clear of the quick key; else the plain A.
15. The F1 page and the hint of Ctrl+A name the chord in English and Russian.

## Code

| kind | its one builder | change |
|---|---|---|
| automatic spells of a unit | `pkg/sim/world.go` Entity | the one number becomes a list, `pkg/sim/autospells.go` |
| order | `pkg/sim/command.go` Autocast | only, join, leave; `AutoSpellsAfter` gives the list |
| choice of the cast | `pkg/sim/spell.go` autoCastOrder | the marked rows in the order of the list |
| World form | `pkg/sim/formwrapper.go` | one section for a series; other Worlds keep their bytes |
| save records | `pkg/sim/actioncontinuation.go`, `pkg/game/currentpartypolicy.go` | a number or a list |
| second game's records | `pkg/game/savform.go`, `pkg/game/missionleaves.go` | the first in the byte, a row for the list |
| book | `pkg/ui/spellbook.go` toggleAutocast | the act of the chord, the turn on a cell |
| help and hint | `pkg/ui/qolkeys.go` helpBody, `pkg/words/text` | one line, two hints |

## Proof

| test | rules |
|---|---|
| `TestASeriesOfSupportOnAutomaticCasting` | 1, 5, 6, 7, 8, 9, 11 |
| `TestReleaseASupportSeriesSurvivesSavesAndTowns` | 3, 11, 12, 13 |
| `TestTheAutocastCommandStoresTheIDAndZeroClearsIt` | 1, 3 |
| `TestTheAutocastAndTheMarkRoundTripAndReachTheDigest` | 11 |
| `TestRightClickOnASpellCellSetsAndClearsAutocastThroughTheSink` | 2, 3, 4 |
| `TestCtrlATogglesAutocastForTheWholeSelection` | 2, 3 |
| `TestHelpBodyListsTheAddedKeys` | 15 |
| `TestOnlyAnAutocastingCellCarriesTheDashedBorderAndItsDashesTravel` | 14 |
| `TestSpellSwitchStopsAnAutocastOfAnOffSpell` | 12, 14 |
| `TestSecondCommandSavesTheSelectedBookSpell` | 13 |
| `TestPassingCastRuleKeepsDrawsAndHash` | 10 |

Release tests at the release: `TestReleaseASupportSeriesSurvivesSavesAndTowns`.

## Open debt

- The second game's own record of a series follows once story 2137's mission rows are in main.
