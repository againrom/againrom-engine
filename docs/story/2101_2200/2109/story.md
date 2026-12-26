# The pages of the starter lie on parchment

## Result

Modules, Missions, Settings and the pages behind them open on a sheet of parchment over the darkened rays.
A click on the red seal in its corner leads one page back.
The sheet is the one the games show their documents on; without it the starter draws its own in the same place.
Each game keeps its own list of modules, and one choice switches them all off for a plain game.
Every setting has a line that says what it does, and every change is kept at once.

## Authority

- Owner: every setting stands on Settings or More settings, each with a line that explains it.
- Owner: a number is typed in a field on the page, with minus and plus beside it, the same field for every number.
- Owner: as alike as possible in every state, with a fallback; the starter's own parchment has no border.
- `DIV-7799` to `DIV-7801` state the differences.

## Rules

1. The sheet is read at run time from the archives of either game, else drawn; all places are the same on both.
2. Modules and Missions have a tab for each game. The list, the ticks and the plain game choice are each game's own.
3. An old settings file gives its one list to both games, each without the modules made for the other alone.
4. A module that will not let the game start says why at its row. Rows stand in the order the game loads them.
5. Missions lists those of the ticked modules; the first is chosen until another is. With none it leads to Modules.
6. Settings holds the folder of each game and the daily settings, More settings all of them by three tabs.
7. Naming a folder removes none; a link goes to the next. A broken one is shown, never chosen, and can be removed.
8. A folder that is no game is not taken, and the line under the page says why.
9. A number outside its range stays open and the line tells the range. Enter or a click elsewhere takes a good one.
10. A click, a taken field and a chosen folder are written at once; closing the window takes an open field.
11. The wheel, Page Up, Page Down and the arrows scroll a long list; a cut line says all of itself under the page.
12. Tab and the arrows go round every choice, Enter does it and stays on the row of its module.
13. All defaults asks for a second click; it leaves the folders, the modules and the starter's language.

## Code

| kind | its one builder | change |
|---|---|---|
| starter page | `app.layout`, `item`, `app.click`, `app.render` | the pages join the front page's way; old controls gone |
| lines, links, tabs, choices, fields | the methods of `paper` | new, used by every page and the front page |
| typed value | `field`, `app.fieldOf`, `app.takeField` | replaces direct edits of the settings |
| settings line | `paper.setting` over `settingsRows` | the row says its tab and whether it is a daily one |
| sheet | `starterart.ReadSheet`, `OwnSheet` | new |
| modules of a game | `settings.Mods`, `launch.ModList` | one list became one for each game |
| saving | `app.keep` | replaces the Save button |
| step through a page | `app.step` | replaces two ways of Tab |

## Proof

| test | rules |
|---|---|
| `TestPagesInEveryState` | 1, 6, 11, 12 |
| `TestTypedNumber` | 9, 12 |
| `TestEnabledModsStandInTheGamesLoadOrderOnEveryBase`, `TestSecondGameHasItsOwnMods` | 2, 3, 4 |
| `TestEveryRefusalStandsOnTheRowOfItsMod` | 4 |
| `TestMissionListShowsTheMissionsOfTheEnabledMods`, `TestAChosenMissionDoesNotMoveToAnotherMod` | 5 |
| `TestNamingAFolderByTypingOrPasting` | 7, 8 |
| `TestEditsThroughTheSettingsViewSaveTheSameFile`, `TestAChangeWritesTheIniAndKeepsUnknownKeys` | 10 |
| `TestWheelAndKeysScrollTheList` | 11, 12 |
| `TestSavedSettingsAreStoredInTheModsSectionAndReadBack` | 13 |

Release tests at the release: none.

## Open debt

- A folder that cannot be used and was not the last played of its game is listed with the first game:
  the settings file does not name its game.
- A player cannot change the load order: the game orders modules by its own rule, so the list has no up and down.
