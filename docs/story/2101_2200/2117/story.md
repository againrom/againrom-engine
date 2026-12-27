# Mod buttons, windows and map lines

## Result

A player opens a mod page from a button or a shortcut in either game.
Several mods can share the same button.
The hunt example shows the player's monster tally in a window and on the map.
A window can show and change the live settings of its mod.
Each player can hide the map lines.

## Authority

- Owner: «добавить в api методы для добавления кнопок в интерфейсы и создание окошек стандартных».
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен».
- DIV-7882 through DIV-7885 cover buttons, windows, shortcuts and map lines in both games.

## Rules

1. A page can open from the main menu, mission menu, settings, panel, hero, inventory or book.
2. A shared button lists pages in mod order, then by fill name. The tenth page is reachable.
3. Script and file pages share the title, text measurement, rows, hits, scrolling and exit.
4. A page reads starter and live values, local choices, the player's tally and an optional controlled party hero.
5. Opening, a local change or a changed snapshot refreshes the window. Painting never calls the script.
6. A press stays off the map and outlives a refresh with the same controls. It can replace or close the page.
7. A failed page closes, drops the held press and says why: in a notice over the main menu, on the map or in the menu.
8. An optional shortcut starts empty. The profile keeps it, conflicts transfer it and Defaults clears it.
9. Up to three enabled lines refresh every five ticks. The player can hide all or individual lines.
10. A game with no entries and no live settings keeps its controls and runs no view script.
11. An entry for a hero opened without one asks the player to select him.
12. The pages of live settings are entries of the same list, in the game options and beside the hero's card.
13. A check box, slider, `ui.set` or `ui.reset` sends the order of the settings page, with its rights, bounds and mark.
14. A list gives the script the row it lights, also after a drag. New labels keep its scroll and the held button.
15. The map shows no pointer, tip or drop of its own under a button. A window over the map leaves the timed save on.

## Code

| kind | its one builder | change |
|---|---|---|
| script | `modrt.loader.execFile`, `limitThread` | bind local callbacks to API 2 |
| local view | `mapWorld.managedMember`, `World.PlayerTally` | read the local slot, bind one live party member |
| buttons | `flow.modEntries`, `windowRun` | group registrations and capture gestures |
| live rows | `App.liveControl`, `FrontEnd.liveOptions` | one check box and slider for both pages |
| page | `flow.modPage`, `settingsPage.layout`, `App.runMapUnder` | share rows, input and the map under a cover |
| controls | `Picker`, `tabStrip`, `AppendStatusBarRuns`, `settingsPicture` | list, tabs, bar and checked picture |
| keys | `missionKeyRows`, `PlayerMissionKeys.bind` | include registered mission pages |
| map | `Viewer.frameLayers`, `hudPicture` | optional buttons and readouts |

## Proof

| test | rules |
|---|---|
| `TestScriptAndFileShareRowsAndHits` | 1, 3, 4, 9 |
| `TestTenPanelEntriesShareOneButton` | 1, 2, 4, 5, 6, 8, 9, 15 |
| `TestFailedPageReleasesMapPress` | 5, 6, 7, 11, 13, 14 |
| `TestModMenuOverflowReachesEveryPage`, `TestModScreenBodyScrolls` | 2, 3 |
| `TestKeysPageRebindsAndMovesATakenKey`, `TestMissionKeysSurviveAProfileReloadPerGame` | 8 |
| `TestAWindowReadsAndChangesLiveSettings` | 4, 13 |
| `TestSettingsRowsCarryTheDraftAndUseThePageControls` | 6, 12 |
| `TestBothExecutorsWalkTheMissionLayers`, `TestUnmoddedGameMenuListIsUnchanged` | 10 |

Release tests at the release: `TestReleaseModPageFromFileUsesSettingsWindow`,
`TestReleaseModScreenInGameMenuRowOpensTheScreen`, `TestReleaseModScreenMainMenuEntryOpensTheScreenAndBackReturns`.

## Open debt

- No places in the town, shop, tavern, school or on the world map.
- No item cells, portrait, book, equipment sets, text field or `ui.row`.
- No choice, radio or number control. A button with `ui.set` serves instead.
- A dialogue or an outcome closes a window for good. The design wants it back when the dialogue ends.
- A button without room is left out. The design moves its group to the Mods menu. A tip hides buttons under it.
- A map button with a long caption shows Mods and has no hint with the whole caption.
- An order dropped at its execution returns the old value without a word.
- No test covers a hero with number zero or the card of another player's hero.
