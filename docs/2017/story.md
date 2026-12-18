# A trigger changes a hero's doll for the rest of the mission

## Result

A mod map's trigger can now give the main hero, a companion hero or another person one of the mod's dolls,
or give back the hero's own doll. The hero's inventory doll and info picture show the chosen doll until the
mission ends. The town and the next mission show the hero's own doll again, because the party never keeps it.
A save taken in the mission keeps the doll, and loading it shows the same doll. The map editor's trigger
wizard offers the action as Change doll, with the mod's dolls and Reset to the usual doll to choose from.

## Authority

- Owner: «в идеале я бы хотел чтобы куклу можно было бы назначить и главному герою и его спутникам героям,
  временно. то есть на время миссии заменяем куклу».
- Owner: «к замене куклы добавил тогда еще вариант в триггеры как действие -- сменить куклу -- далее выбор
  конкретной куклы, либо сброс на дефолт»; «дальше по кампании не надо».
- Claims TRIG-ACT-004 (no original action past 34) and HERO-DOLL-078 (the doll is the figure folder and face).
- DIV-6673 added.

## Rules

1. Change doll gives the named unit the chosen doll; a later one replaces it; doll 0 gives back its own.
2. While a unit holds a given doll, its inventory doll and its info picture draw that doll's figure folder and face.
3. The party record never stores the doll: the town and the next mission draw the hero's own doll.
4. A SAV written in the mission keeps each given doll, and its LOAD draws the same doll; a mission with none saves none.
5. The trigger wizard offers Change doll under Units with the mod's dolls and Reset to the usual doll.

## Code

| kind | its one builder | change |
|---|---|---|
| script operation | `pkg/scriptprofile/ops.go` operation table, `extendedops.go` `ExtendedOps` | one row per game, opcode 0x410c, slot kind `ParamDoll` |
| script action executor | `pkg/sim/script.go` `World.runInstantObserved` | one case writing `World.missionDolls` |
| World byte form | `pkg/sim/formwrapper.go` `formWrappers` | DOL1 wrapper, version 157, written only while a doll is held |
| SAV script program | `pkg/game/currentscriptprogram.go` `currentScriptProgram` | `Dolls` field: capture, bound, remap, restore |
| doll figure | `pkg/game/figures.go` `mapWorld.unitFigure`, `world.go` `refreshEquipment` | both read `withMissionDoll` |
| wizard parameter | `pkg/ui/mapeditorwizard.go` `presetFields`, `pkg/game/mapinspectionscriptchoices.go` `scriptTargets` | `wpDoll` choices: mod dolls, then the reset |
| doll value | `pkg/mod/dolls.go` `DollValue`, `DollOfValue` | figure place times 1000 plus face |

## Proof

| test | rules |
|---|---|
| `TestChangeDollActionGivesResetsAndKeepsTheDoll` | 1 |
| `TestMissionDollDrawsAndCrossesSAV` | 2, 3, 4 |
| `TestEveryExtendedOperationIsRefusedAtTheEditThatWritesIt` | 5 |
| `TestWizardPresetsJoinOperationRows` | 5 |

Release tests at the release: none.

## Open debt

- The editor's map check does not refuse a doll value no mod doll carries; such a doll draws no figure.
- Story 2014's picture picker can replace the plain doll list of the wizard.
