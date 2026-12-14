# One game-menu page table with one open, apply and close path

## Result

Nothing changes for a player: both games' in-game menus, game options, sound options, key bindings, diplomacy settings,
quest objectives and exit confirmations look and act as before. Every page of the game menu is now one row of data
naming how it opens, keeps and drops its draft, how it sizes its list and which presentation it uses. One open path,
one apply path and one close path read the open page's row without branching on page identity, so a new settings page
can be added as a single row.

## Authority

- Owner: «Все пять по очереди»; this is the fourth of the five. One builder per kind; data in, every instance built by
  that one builder.
- Architecture audit `7c2805af` (fourth item: game-menu pages as data).

## Rules

1. Opening a game-menu page drops any prior page's draft and opens the new page's draft through one shared path.
2. Confirming a page applies its draft through one shared path and stays on the page when persistence refuses.
3. Cancelling, pressing Escape or closing the game menu drops the active page's draft without applying it.
4. Both games' menus, options, sound options, diplomacy, keys, objectives and confirmations behave as before.

## Code

| kind | its one builder | change |
|---|---|---|
| game-menu page table | `pkg/ui/menupages.go:71` `gameMenuPages` | nine pages as `menuPageRow` data (:49), built in `init` |
| page open and rebuild | `pkg/ui/save.go:184` `rebuildGameMenu` | drops old row, opens new row, runs `refresh`, sizes window and focus |
| page apply and actions | `pkg/ui/save.go:272` `applyGameMenuAction` | `gameMenuPageReturn` calls `keep`; opening actions look up `openAction` |
| page close and drop | `pkg/ui/save.go:517` `closeGameMenu` | calls `dropMenuPage` (also on `finishContinuedMission` and `runModAction`) |
| settings and menu draw | `pkg/ui/settingspage.go:89` `settingsPage`, `pkg/ui/dialog_menu_draw.go:14` `GameMenuPanel` | read `settings` and `picture` from the active row |
| menu input and window | `pkg/ui/app.go:3252` `stepGameMenu`, `pkg/ui/missionmenu.go:322` `shownWindow`, `pkg/ui/flow.go:1540` `escape` | read `step`, `window`, `panel` and `root` from the active row |

Named shapes on `menuPageRow` (`pkg/ui/menupages.go:10-44`) and the rows that use each:
`menuListWindow` (`menuWindowFixed` seven rows: Quest Objectives and the three confirmations; `menuWindowAll` all rows
with at least seven slots: Root, Game Options, Sound Options, Diplomacy, Keys); `menuPageFocus` (`menuFocusCaller`
default on eight rows; `menuFocusLast` on Quest Objectives); `menuPanelKind` (`menuPanelCurrent` default;
`menuPanelTown` on End Quest, Abort Game and Mod Action confirmations).

Row hooks and flags: `root` (Root only, for Escape and town root placement); `openAction` and `openFocus` (the seven
action-opened pages, with profile focus on End Quest and Abort Game); `rows` (all nine rows); `refresh` (Root only, for
`refreshGameMenuGates`); `open`/`keep`/`drop` (Game Options, Sound Options, Diplomacy; `open`/`drop` only on Quest
Objectives); `settings` (Game Options, Sound Options, Diplomacy, Keys); `window`/`picture`/`step` (Quest Objectives
only).

## Proof

| test | rules |
|---|---|
| `TestMenuPageAddedAsRowOpensAppliesAndClosesThroughTheOnePath` (new) | 1, 2, 3 |
| `TestMenuPageNotComparedOutsideRows` (new, `internal/archtest`) | 1, 2, 3 |
| `TestGameOptionsPositiveSpeedPositionsUseTheMillisecondTable`, `TestGameOptionsZeroSpeedPausesOnlyTheMissionAndPreservesTheDefault` | 1, 2, 4 |
| `TestSoundOptionsEscapeDiscardsLocalChoicesAndRetainsImmediateChanges` | 1, 3, 4 |
| `TestAcknowledgments1188CheckboxAcceptanceCancelAndFailedWrite` | 1, 2, 3, 4 |
| `TestDiplomacyWindowColumnsOkAndCancel`, `TestKeysPageRebindsAndMovesATakenKey` | 1, 2, 3, 4 |
| `TestSecondGameTownMenuRowsPostTheirActions` | 4 |

Release tests at the release: `TestReleasePauseMenuVisitsEveryDestination`,
`TestReleasePauseMenuCoversFullActionPopulation`, `TestReleaseGameOptions1186PreferencesAndCheckpoints`,
`TestReleaseGraphicsOptions1190InstalledMenusAndColdLoad`, `TestReleaseSoundOptions1187InstalledControls`,
`TestReleaseSettingsDialogsReadInstalledRows`, `TestReleaseFunctionKeysSaveLoadAndDiplomacy`,
`TestReleaseQuestObjectivesAndMainMenuHall`, `TestReleaseTimedAutosaveCurrentStateAndOptions`.

## Open debt

- none
