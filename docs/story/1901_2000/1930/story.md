# One list page builder for Save, Load, the first save page and the character page

## Result

Nothing changes for a player: the Save and Load pages, the first game's save page and the character page look,
refuse presses and sound as before in both games. In the code every difference between these pages is a value of
the page: what fills the screen under it, which sounds its controls request, and what a control with nothing to act
on does. The one painter and the one input step read those values, so a fix to hover, press, the disabled look or a
press sound reaches every page.

## Authority

- Owner: «Все пять по очереди»; this is the second of the five. One builder per kind, data in.
- Audit `pipeline/reviews/arch-audit-7c2805af.md`, row 2 and recommendation 2 (K-302).

## Rules

1. Each page's ground is one value: a picture, a colour or the menu's backdrop; it decides the frame and menu window.
2. Each page's control sounds are one value: press and release members by control, and the common control sound.
3. A control with nothing to act on takes one state from the page's blocked rule: disabled, or drawn live and inert.
4. Save, Load, the first save page and the character page look and sound as before in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| list page paint | `pkg/ui/load_draw.go:94` paintPage | paints `pageGround` (:63) and asks it for the frame (:88) |
| list page step | `pkg/ui/load_window.go:473` pageSounds and controlState | no page-only flag in the step |
| control state | `pkg/ui/save_dialog.go:205` controlState, table `blockedStates` :201 | `plaquesLive` is the rule value `blocked` |
| page sounds | `pkg/ui/savepage.go:144` pageSounds in SavePageProfile | press, release and common sound in one value |
| menu window | `pkg/ui/missionmenu.go:288` menuWindowShown | reads the ground; `standalone` is gone |

Fields that remain, each read by the one painter or step: `plaques` and `preview` (character page: the panel its
buttons are and the selected row's sheet; empty elsewhere), and the file browser row's `fitButtons`,
`selectNameOnOpen`, `reportDeletePath` and `deferredText` (first save page only: its captions fit, its name starts
selected, its headless state names the delete path, its captions wait for the host's font). Each is a value of the
page or its profile row, not a branch on which page it is.

`background`, `artOnly` and `standalone` folded into the ground. The composed room page's press still refuses by
kind, not by the disabled value: audit row 3, its own story.

## Proof

| test | rules |
|---|---|
| `TestListPageAddedAsDataPaintsAndStepsThroughTheOnePath` (new) | 1, 2, 3 |
| `TestListPageHasNoPainterCallback` (extended: the removed fields stay gone) | 1, 3 |
| `TestMultiplayerPageControlsShowTheirStatesAndSounds`, `TestCharacterPageIsTheFullScreenFrame` | 1, 2, 3, 4 |
| `TestSavePageRowsCarryWheelAndSound`, `TestSaveScreenSharesTheListPageHandlers` | 2, 4 |
| `TestSecondGameLoadPageAsksInTheSameWindow`, `TestFirstGameLoadPageStillAsksInItsBody` | 3, 4 |

Release tests at the release: `TestReleaseMultiplayerOpensTheCharacterList`, `TestReleaseMultiplayerRouteFirstGame`,
`TestReleaseSecondGameMultiplayerRoute`, `TestReleaseSaveDialogUsesInstalledFontWithoutClipping`,
`TestReleaseSaveDialog1173TownPairOverwriteAndRefusal`, `TestReleaseSharedDialogFrames1185`,
`TestReleaseSecondGameSavePageWritesSlotsAndLoadPageLoadsThem`, `TestReleaseLoadPageListsEveryModMismatch`.

## Open debt

- Audit row 3: the composed room page's press reads the kind, not its disabled value.
