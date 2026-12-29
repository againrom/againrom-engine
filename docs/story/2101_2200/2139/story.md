# Rooms on the town square

## Result

A mod can put a button on a town square and open a room of its own.
The player can switch party members, read their skills and look through their packs and spell books.
A list can put a value beside each name and update the commands as the selection moves.
Buttons can show a frame, a filled face or the carved plate of the town.
The editor shows the square and the room and points out what a panel cuts off.

## Authority

- Owner: «A script does not ask which game it runs in»
- Owner: «A call does not ask where it was made»
- Owner: «If it was not stated explicitly, that must not be.»

## Rules

1. A town can have a word of its own. Shipped towns keep their words and another town cannot take one.
2. A placed button fits the square. A collision leaves the side button where it fits and Alt+M everywhere.
3. A room has up to eight panels, four commands and 64 controls. Each control ID and each hint belongs once.
4. The pane selects the member for the page and its buttons. Focus keeps its place. Escape closes the top layer.
5. The pack and book show the selected member. Looking through them leaves the party unchanged.
6. A press runs its calls with or without `return`: changes in order, then the leaving, then the messages.
7. The checker names a forbidden call through a helper and two hints on one element.
8. A headless run can picture the square and room, press a button by ID and read the message.
9. Only a game entry adds a script row to the game menu. A window can have both a town and a game entry.
10. A button can be filled, framed or carved. A plate keeps its ends and its height. A missing plate falls back.
11. A list pair shows its value at the right. Selection updates commands at once and stays within the new list.
12. Functions with literal defaults or none can appear in any order. Loads and computed defaults keep their order.
13. Buttons and lists use their own handler or the common one. A button needs one. A list can just select.

## Code

| kind | its one builder | change |
|---|---|---|
| town row | `pkg/mod/towns.go` townKeys | read, merge, edit and write the town word |
| entry | `pkg/ui/modtown.go` placeTownButtons | measure and place on each matching square |
| script file | `pkg/modrt/held.go` execFile | place functions after leading loads before compilation |
| script element | `pkg/modrt/pages.go` pageCall | panels, commands, hints and messages |
| room | `pkg/game/modroom.go` modRoom.Frame | supply the town room page, pack, book and pane |
| drawing checks | `pkg/modrt/pagecheck.go` drawChecks | follow named calls from each fill |
| preview | `pkg/ui/mapeditormodscripts.go` previewPage | open the page with a sample party |
| button | `pkg/ui/widgetbutton.go` drawPushButton | share the face of an entry, a panel button and a command |

## Proof

| test | rules |
|---|---|
| `TestWriteTownsHoldsEveryKeyTheDecoderReads` | 1 |
| `TestTownLayerRefusals` | 1 |
| `TestModTownsPageAddsATownWithNamesDescriptionAndPicture` | 1 |
| `TestTownModButtonAndList` | 2 |
| `TestTownEntryNeedsAnExplicitGameRow` | 9 |
| `TestTheControlsOfAModWindow` | 9 |
| `TestScriptDefinitionOrder` | 12 |
| `TestFailedPageReleasesMapPress` | 13 |
| `TestTownRoomCalls` | 3, 4, 6, 7, 9, 10, 11, 13 |
| `TestTownRoomFromSquareToExit` | 2, 4, 5, 6, 10, 11, 13 |
| `TestReleaseHeadlessPointerActionsReachTheTown` | 8 |

Release tests at the release: `TestReleaseHeadlessPointerActionsReachTheTown`.

## Open debt

none
