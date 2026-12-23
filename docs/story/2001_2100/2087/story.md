# A run without a window sees and drives the mission screen

## Result

A scenario that plays without a window can now write a picture of the mission screen: the map with its
buildings, units and fog, the panels, and any dialogue or menu that is open. It can also list the units the
player sees and every text on the screen. All text it prints is readable on the Russian install, and a button,
a list row or a reply is chosen by the text that was printed. An arrow key moves the view as it does in the window.

## Authority

- No claim covers the run without a window: it is a tool of our own and shows what the window shows.
- `MENU-237` to `MENU-242`: the paint order of the mission screen, which the picture follows.
- `TERR-FOG-083`, `TERR-FOG-084`: the fog's levels and the table that darkens a pixel.
- `DLG-PANEL-035`: the shadow of a dialogue's frame over the scene.

## Rules

1. When a scenario asks for a frame on the mission screen, it gets the whole screen at its own size.
2. The picture is painted by the window's own list of steps; it has no order or layout of its own.
3. The picture leaves out the pointer, the frame rate, the debug readout and the smoothed glyphs.
4. When a version 11 scenario captures, it gets each unit the fog lets the player see, and no other.
5. When a version 11 scenario captures, it gets the texts on the screen, each with the place it stands in.
6. When a run prints a text of the game, the text is UTF-8 on every install; a text held in UTF-8 stays as it is.
7. When a target is a text the run printed, its one control is found in any letter case; two are refused.
8. When a dialogue offers replies, a reply is chosen by its text, and the word notice chooses the lit one.
9. When a version 11 scenario presses or holds an arrow key on the map, the view moves.

## Code

| kind | its one builder | change |
|---|---|---|
| mission screen | `missionLayers` in `pkg/ui/missionframe.go` | every step the window paints has a processor step |
| picture without a window | `headlessPartRows` in `pkg/ui/headlesspicture.go` | one new part, the whole screen |
| fog | `drawShroudTiles` in `pkg/ui/shroud.go` | a processor target reads the same tiles and table |
| game menu over a mission | `planGameMenu` in `pkg/ui/missionmenu.go` | the plan at the screen's own size |
| control named by text | `headlessMatch` in `pkg/ui/headlesstext.go` | every list, room, panel and menu finds its one match here |
| font text as UTF-8 | `fontTextCodec` in `pkg/game/mapinputrules.go` | read by the scenario runner |

## Proof

| test | rules |
|---|---|
| `TestReleaseHeadlessMissionScreenIsSeenReadAndDriven` | 1, 4, 5, 6, 7, 9 |
| `TestHeadlessReplyIsReadAndChosenByItsText` | 1, 5, 6, 7, 8 |
| `TestMissionLayersNameWhatTheCPUFrameSkips` | 2, 3 |

Release tests at the release: `TestReleaseHeadlessMissionScreenIsSeenReadAndDriven`.

## Open debt

- A mission-stage scenario still refuses mods: that stage builds no front end.
- A pointer step has no place for a unit or a cell a capture listed.
