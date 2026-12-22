# The town frame paints from a second layer set of the one layer list

## Result

Nothing a player sees changes: every town and mission picture stays pixel for pixel as before. The town rooms, the
world map and the game menu over them now paint from one ordered list of steps, the same kind of list the mission
screen paints from. The game menu over a town, with its darkening and its shadow, is one step of that list, planned
the same way in the window and in the headless capture, so the two can no longer drift apart.

## Authority

- Owner, card q-town-layer-list: «Да, отдельной историей после папок документов».
- TOWN-618 (Medium for the town): a room paints its own content, then its children in list order; the tip popup is a
  child of the room view (TOWN-516). The town room composer paints the scene, the character pane, the message line,
  the book, then the tip panel and the doll tip; that agrees with the claim as far as it reads. Whether the town's
  message line is own content or a child is not read (Unknown), so the order is kept.

## Rules

1. When a screen other than the mission is drawn, one list orders it: room, dialogue, game menu, tooltip, pointer.
2. When the game menu is open over a town, one menu plan places its darkening, shadow and window in both frames.
3. When a step cannot be composed on the CPU, the list names what the headless frame skips.
4. When a town or mission frame is drawn, its pixels are the base's.

## Code

| kind | its one builder | change |
|---|---|---|
| frame layer list | `frameLayer`, `drawLayerSet`, `composeLayerSet` (`pkg/ui/missionframe.go`) | the set is data |
| mission frame | `missionLayers` | unchanged; walked by the two executors |
| town frame | `townLayers` (`pkg/ui/townframe.go`) | new set; `App.Draw` and `headlessFrame` run it |
| game menu layer and shadow | `planGameMenu` (`pkg/ui/missionmenu.go`) | the wide town canvas is a target of the one plan |
| town menu copies | none | `paintGameMenuOnWideCanvas` and the menu block of `headlessFrame` removed |

## Proof

| test | rules |
|---|---|
| `TestTownLayersNameWhatTheCPUFrameSkips` (new) | 1, 3 |
| `TestBothExecutorsWalkTheTownUnderAnOpenMenu` (new) | 1, 2 |
| `TestMissionLayersNameWhatTheCPUFrameSkips`, `TestBothExecutorsWalkTheMissionLayers` (unchanged) | 3, 4 |
| `TestTheDrawPathComposesBothSurfaces`, `TestTheFrameUnderAnOpenGameMenuHoldsAcrossTicks` (unchanged) | 2, 4 |

Release tests at the release: `TestReleaseHeadlessFrame*`, `TestReleaseHeadlessExampleNamesAndPicturesTheModTown`,
`TestReleaseHeadlessPointerActionsReachTheTown`, `TestReleaseDialogueBackdropTownPlayerRoutes`,
`TestReleaseDialogueBackdropMissionPlayerRoute`, `TestReleaseFigureRegressionTown`,
`TestReleasePauseMenuVisitsEveryDestination`, `TestReleaseSecondGameMenuDrawsInstalledArt`,
`TestReleaseAClickOutsideTheEscMenuReachesNothing`, `TestReleaseModScreenInGameMenuRowOpensTheScreen`.

## Open debt

- The headless town frame skips the placement in the window (`headlessWindowFrame` places every native frame, also
  cutscenes) and the pointer.
- `internal/archtest` guards the walks of `missionLayers` only; `townLayers` has no static guard yet.
- Notes: `review/story1942-town-layers`.
