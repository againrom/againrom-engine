# A variable has the modder's number and name; the editor finds its place in the game

## Result

A modder gives a variable any number and a name in the same step in which he makes it, inside the trigger window.
The editor works out where the game can keep it, so no variable loses its value to the game or to a condition.
When a new condition needs that place, the variable moves with everything that names it, and one Undo takes it back.
The map stays an ordinary map for the original game.

## Authority

- Owner: «Надо самостоятельно понимать, что может взять игра и давать моддеру другую переменную. Я бы вообще
  сделал ссылку вида our_id => calculated_id, и при записи карты это как то пересчитывать и восстанавливать.»
- Owner: a modder could not name a variable while he made it in a trigger; New variable now asks number and name there.
- `SAV-650`, `SAV-658` (High): the first game itself writes registers 90 to 93; `TRIG-ACTIONWRITE-135`: an action, 90.
- `R2-SESSION-265`, `R2-ENGINE-1451` (High): the second game writes 900, 901, 902 and 999.
- `MISSION-SLOT-008` (Medium): a variable and the condition of the same position share one register.
- DIV-6972: the numbers and the cells. DIV-6973: no condition on the register that counts the passes.

## Rules

1. When New variable is chosen, one prompt asks a number, with a free one filled in, and a name that may stay empty.
2. When a trigger window is cancelled, the names typed in it are not kept.
3. When a variable is shown, chosen, checked or refused, or a tool names it, its number stands, never its cell alone.
4. When a variable gets a cell, it is none of a condition, of the game itself, of another variable or of a once reply.
5. When a condition comes to need a variable's cell, triggers, conditions and once replies follow in one undo step.
6. When a map is saved, map and dialogue files hold cells; opening restores numbers and names from the variables file.
7. When every number is its cell and no name is given, a save changes no byte and writes no variables file.
8. When a map writes a variable in a cell the game or a condition writes, the check names it; one button moves it.
9. When the variables file disagrees with the map, the map's cells stay and the editor names the variables to look at.
10. When a variable comes to the number of a once reply, New variable refuses it; a copy or a tool renumbers the reply.
11. When an original map would get a condition on the register that counts the passes, the editor offers to extend it.

## Code

| kind | its one builder | change |
|---|---|---|
| free cell | `pkg/game/mapinspectionwizard.go` variableFree | the hotfix's test, now with the game's own cells and the map's room |
| variables of a map | `pkg/game/mapvariables.go` variableNumbers | new: numbers, cells, references and moves, in the one edit route |
| the game's own registers | `pkg/scriptprofile/profile.go` Own, Checks | new data of the script profile |
| variables file | `pkg/game/maptextpages.go` encodeMapLabels | one more field, `number` |
| naming | `pkg/game/mapvariables.go` LabelVariable | also renumbers and declares; the prompt is its one window |
| number and name prompt | `pkg/ui/mapeditorvariablenames.go` askVariable | new rows of the prompt that named a variable |
| map check | `pkg/game/mapcheck.go` mapRules | one row, `variable-cell` |

## Proof

| test | rules |
|---|---|
| `TestVariableNumbersSurviveASaveAndAnOpen` | 2, 3, 4, 6, 7, 8, 10 |
| `TestAConditionThatTakesAVariablesCellMovesTheVariable` | 3, 5 |
| `TestScriptsNewVariableIsALabelledRegister` | 1, 3 |
| `TestScriptNewVariableAndOpenStack` | 1, 2 |
| `TestScriptsVariableLabelsFileBesideTheMap` | 6, 7, 9 |
| `TestDialogueOnceMarkSkipsTheVariableThatCountsTheScriptPasses` | 4 |
| `TestSecondMapWizardGivesAVariableOfAnyNumberACell` | 3, 4 |
| `TestTriggerWizardAsksToExtendTheMapForAConditionOnThePassCount` | 11 |

Release tests at the release: `TestReleaseMapEditorParameterChangedPicksSaveReopenCompile`.

## Open debt

- DIV-6972: 900 to 999 is kept off whole in the second game; the claims name four of its registers.
- A trigger copied before a forced move of its map and pasted after it can bring the variable under another number.
- The first save of a map just extended leaves its numbers and names unwritten and says so; the next save writes them.
- The check of a whole mod names variables of missions that are not open by cell, and skips their once replies.
- A save made before a variable moved holds values by cell; a moved variable starts with its new cell's old value.
