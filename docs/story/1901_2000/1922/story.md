# The multiplayer map menu and the Diplomacy Settings window

## Result

On a multiplayer map the menu lists Diplomacy, Game Options, Sound Options, Keys, Quest Objectives, End Quest and
Return to Game; it has no Save Game and no Load Game. Diplomacy opens the Diplomacy Settings window: the install's
title and header, one bar per other side with its name and a checkbox under each column, then OK and Cancel.
OK makes the local side an enemy, an ally or sight-sharing toward a side as marked; Cancel changes nothing.
The single-player menu keeps its rows. The silent column is kept but does nothing yet.

## Authority

- Owner, two screenshots: «главное меню выглядит так на карте мультиплеера», «Дипломатия».
- Owner: «просто убираем SAVE GAME».
- R2-ENGINE-2712: Load and Diplomacy are exclusive rows of the mission menu; the labels' marks key the rows.
- R2-ENGINE-1794 (bit 0 hostile, bit 1 ally), R2-ENGINE-2652 (bit 0x10 vision), AI-DIPLO-004 (first game's bit 0).
- DIV-6299: the window's population, its write and the silent column are Unknown; DIV-4939 keeps the Keys row.

## Rules

1. On a multiplayer map the menu is Diplomacy, Game Options, Sound Options, Keys, Quest Objectives, End Quest, Return.
2. On a multiplayer map no Save Game or Load Game row is listed; a campaign map keeps both and lists no Diplomacy.
3. Each row is keyed by its label's mark (Game ~Options, Sou~nd Options); Diplomacy, unmarked, takes D.
4. The window shows the install's title and header, seven bars, OK and Cancel.
5. Each listed side has a checkbox under every header word after Player: three in the first game, four in the second.
6. A click marks the window's copy only; Cancel and Escape drop it.
7. OK sets the local side's relation bits toward each side: enemy 1, alliance 2, visible 0x10, other bits kept.
8. Silent is kept for the map and shown again; it changes nothing (DIV-6299).

## Code

| kind | its one builder | change |
|---|---|---|
| game menu rows | `pkg/ui/menurows.go:115` firstGameMenuRows, read by gameMenuRootRows | Diplomacy's condition `menuRowNoLoad` (:90) |
| menu settings window | `pkg/ui/settingspage.go:89` settingsPage, drawn by settingsPicture (:103) | Diplomacy page as data, `pkg/ui/diplomacypage.go:46` |
| checkbox | `pkg/ui/widgetchoice.go:107` drawChoiceGroup through settingsCheck | used as is |
| framed bar | `pkg/ui/settingspage.go:145` settingsBar, the push-button bevel | new control kind |
| install words | `pkg/game/installtext.go:754` the dialogs `d` reader | rows 145, 79, 0, 1 |
| game menu profile | `pkg/game/gamefiles.go:294` secondGameMenu | DiplomacyColumns |
| diplomacy state | `pkg/game/gamemenu.go:14` gameMenuContext, OK at `:57` keepDiplomacy | marks from the relation byte |
| relation write | `pkg/sim/command.go:259` SetRelation, `pkg/sim/relations.go:243` setBits | new command kind 0x4b |

The window's draft follows Game Options' draft (`pkg/ui/save.go:250` rebuildGameMenu). The silent marks live in
the map world and enter no simulation or save. Evidence and the picture comparison:
`review/story1922-mp-menu/RESULT.md`.

## Proof

| test | rules |
|---|---|
| `TestSessionMapMenuListsDiplomacyAndNoSave` | 1, 2, 3 |
| `TestDiplomacyWindowColumnsOkAndCancel` | 4, 5, 6 |
| `TestGameMenuContextReadsLiveOrderedRelations` | 7, 8 |

Release tests at the release: none.

## Open debt

- The silent column's effect and the original window's rows and OK message wait for a claim (DIV-6299).
