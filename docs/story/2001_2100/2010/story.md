# The doll screen takes a worn item off by double click and its corners by one click

## Result

On every doll screen, the mission hero screen and the town shop pane, double-clicking a worn item
now takes it off into the pack, and a single click on one of the pane's corner buttons presses that
button. A single click on a worn item no longer takes it off. Dragging a worn item works as before,
and both games follow the same rule.

## Authority

- Owner: «делаем съем через дабл клик как в оригинале».
- Claims TOWN-344 and TOWN-346: the character figure widget has six corner rectangles on
  `WM_LBUTTONUP`.
- Claims TOWN-349 and TOWN-350: the per-pixel slot map is sampled on `WM_LBUTTONDBLCLK` and
  on drag, and the slot pick-up takes the worn item off.
- Claim MENU-143: a double click is the system's second left press inside its time and rectangle.
- DIV-308 closed; DIV-2871 amended; DIV-6649 added for the second game.

## Rules

1. A single left click on a corner rectangle presses its corner, and a single click on a marked slot raises no take-off.
2. A double click on a marked worn slot raises one take-off, also under a corner, and does not press the corner again.
3. A drag begun on a worn slot still takes it off into the pack or drops it to the ground as before.
4. Every doll screen (mission hero screen and town shop pane) in both games takes a worn item off by double click.

## Code

| kind | its one builder | change |
|---|---|---|
| mission hero screen gesture | `pkg/ui/command.go` `Viewer.command` | double click on a marked slot raises the take-off request; single click raises none; drag unchanged |
| town shop pane gesture | `pkg/ui/app.go` `stepTownAt` | double click on a marked doll slot takes it off; single click on a corner presses it; drag unchanged |
| double-click detector | `pkg/ui/doubleclick.go` `doubleClick.observe` | reused through `appInput.PrimaryDouble`, no second detector |
| doll pane hit test | `pkg/ui/dollhover.go` `dollSlotAt` | reused through `Viewer.dollHover`, no second hit test |
| corner rectangles | `pkg/ui/characterpane.go` `CharacterPaneCornersAt` | reused through `Viewer.characterPaneCornerAt` and `ShopScreenView` |
| take-off action | `pkg/game/world.go` `mapWorld.enqueueUnequip` | the double click reaches the same drain and command as the drag |
| divergence rows | `docs/divergences/*.md` by subsystem | DIV-308 closed; DIV-2871 amended; DIV-6649 added |
| story document | `docs/2010/story.md` | recorded |

## Proof

| test | rules |
|---|---|
| `TestDollDoubleClickUnderATopCornerTakesOffAndSingleClickPressesTheButton` | 1, 2, 4 |
| `TestShopDollSingleClickKeepsWornItemAndDoubleClickTakesItOff` | 1, 2, 4 |
| `TestADoubleClickOnADollSlotWithoutSlopUnequips` | 1, 2 |
| `TestDollFigureSlotAtAnswersUnderAMultiUnitSelectionLedByTheSubject` | 1, 2 |
| `TestAFallbackOnlySlotOneIsTakenOffLikeAnyOther` | 1, 2, 3 |
| `TestDragDollSlotToPackUnequips` | 3 |
| `TestDollTapStillUnequipsAfterATremorWithinTheSlot` | 3 |
| `TestReleaseInspectionLivePanels` | 2 |
| `TestReleaseItemInformationHasNoPriceLine` | 2 |
| `TestReleasePackItemDraggedOntoThePaneIsWornInBothModes` | 2, 3 |
| `TestReleaseInventoryDropOutsideWindowLandsAtFeet` | 2 |

Release tests at the release:

- `TestReleaseInspectionLivePanels`
- `TestReleaseItemInformationHasNoPriceLine`
- `TestReleasePackItemDraggedOntoThePaneIsWornInBothModes`
- `TestReleaseInventoryDropOutsideWindowLandsAtFeet`
- `TestReleaseInventoryDropGroundBlockedLandsAtFeet`
- `TestReleaseInventoryDropOccupiedLandsAtFeet`
- `TestReleaseInventoryDropStructureLandsAtFeet`
- `TestReleaseInventoryDropOffMapLandsAtFeet`
- `TestReleaseInventoryDropUnreachableLandsAtFeet`
- `TestReleaseInventoryDropInsideWindowKeepsAim`

## Open debt

- A drag released back on its own worn slot still takes the item off; no claim shows the original does it.
- DIV-6649 waits for a second-game claim reading the hero screen's worn-item double click.
- DIV-2871 keeps the system double-click time and pixel base Unknown.
