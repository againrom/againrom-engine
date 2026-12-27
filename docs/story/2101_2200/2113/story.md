# Mod pages share the settings window

## Result

A page shows the ID of its mod above its title and keeps Close in view.
When the pages no longer fit on a menu, Mods opens a scrolling list.
Town and mission menus highlight the selected button again on return.
Existing mods keep their pages and mission actions in both games.

## Authority

- Owner: «Как раз проверим нашу унификацию UI». One builder per kind of window and control.
- `DIV-1894` through `DIV-1897` cover pages, menus and navigation. `DIV-1906` covers mission actions.

## Rules

1. A mod file keeps its paragraphs, lists, table cells, menu labels and actions in the selected language.
2. Every page is reachable in registration order. A long menu opens a list with keyboard and mouse selection.
3. The mod ID and Close belong to the window. Scrolling moves the body. Escape goes back one level.
4. A release must match its press. Blank rows have no action or tip. A page change drops the press.
5. The game keeps its control positions, draft values, focus order and button sounds.
6. Mission actions keep their own gates and confirmation. A page keeps the host menu's pause and placement.
7. Town and mission page buttons show focus and press. Escape restores the highlighted entry.
8. Editor help in both languages explains scrolling and separate mission actions.

## Code

| kind | its one builder | change |
|---|---|---|
| page file | `mod.ParseScreens`, `ScreenData.CheckActions` | keep action uniqueness across files without a menu limit |
| editor page | `addScreen` | append to the main menu by default |
| menu entries | `flow.modEntries` | reserve the list entry when the pages exceed the available rows |
| window | `settingsPage.layout`, `settingsPicture`, `stepSettingsPage` | typed controls with bounds and actions for both sources |
| focus and press | `windowSpec`, `windowRun` | hit the same controls that Tab visits |
| menu button | `gameMenuRow.button`, `composeGameMenuPanel` | keep literal captions on direct buttons and Mods |
| list | `listBox.visibleEntryAt`, `Picker`, `scrollOwner` | restrict press, release and hover tips to painted entries |
| tab, field and choice | `tabStrip`, `widgetkit.EditText`, `dropdown` | share the existing widgets in settings rows |

## Proof

| test | rules |
|---|---|
| `TestReleaseModPageFromFileUsesSettingsWindow` | 1, 3, 5 |
| `TestModLinesLayOutEachKind`, `TestModScreensPageKeepsFileAndGatesSave` | 1, 2 |
| `TestEditorScreensHelpExplainsOverflowAndMissionActions` | 8 |
| `TestMenusKeepModOrderAcrossMods` | 2 |
| `TestModMenuOverflowReachesEveryPage` | 2, 3, 4 |
| `TestModScreenBodyScrolls` | 3 |
| `TestModListBlankRowsDoNotOpenOrDescribeAPage`, `TestEveryFormerLocalLatchRunsTheKitCases` | 4 |
| `TestSettingsRowsCarryTheDraftAndUseThePageControls` | 5 |
| `TestSettingsPagesFramesInEachLanguage` | 5 |
| `TestModActionRestartAsksBeforeItActs` | 6 |
| `TestReleaseModScreenInGameMenuRowOpensTheScreen`, `TestModMenuButtonsShowFocusAndPress` | 6, 7 |
| `TestPlacementOperationsAnswerAsTheBaseBranches` | 5, 6 |

Release tests at the release include `TestReleaseModPageFromFileUsesSettingsWindow` in both games,
`TestReleaseModScreenInGameMenuRowOpensTheScreen` and `TestReleaseModScreenMainMenuEntryOpensTheScreenAndBackReturns`.

## Open debt

- Script-built rows, live settings and a panel button wait for the next mod UI steps.
