# One painter for the save, load and character lists

## Result

The character list keeps its window or full screen in both games. Picking a character still shows the
available details, and New leaves the character panels empty. Save and Load keep their rows, buttons
and confirmations. All three lists now use the same drawing code.

## Authority

- Owner «Все пять по очереди» and the rule that one builder draws every instance from data.
- Architecture audit `arch-audit-114a30fe`, finding and remedy 3 (K-302 and K-312).

## Rules

1. Save, Load, map choice and the character list use one painter. A page carries no drawing callback.
2. With a complete loader the list fills its column and the commands use the generator plaques.
3. A stored character supplies the counts, card and figure. New reads no sheet and shows the empty portrait.
4. The list keeps its hover, press, disabled and confirmation states, including Rename and an optional Delete.
5. Without a usable loader the character list keeps the load window, its own title, actions and New row.

## Code

| kind | its one builder | change |
|---|---|---|
| list page | `pkg/ui/load_draw.go` paintPage | draws all pages from data, including the optional preview |
| character list layout | `pkg/ui/characterframe.go` CharacterFrame.place | supplies pictures, button slots, row style and preview words on the load page |
| backdrop | `pkg/ui/townpane.go` drawTownPane and `copyNative` | copies the board and column, then overlays the card seam |
| list rows | `pkg/ui/load_window.go` pageListBox and `drawPageList` | keep the shared pitch, font and ink inputs |
| command | `pkg/ui/controllayout.go` saveLayout and `paintPage` | pageButtonControls binds the same rectangles to drawing and input. Rename is a PageButton |
| plaque panel | `pkg/ui/chargen_page.go` generatorCommandPanel | takes button states from the generator or the list and calls buildButtonPanel |
| selected row | `pkg/ui/characterframe.go` pagePreview.draw | draws only counts, CardView and drawGeneratorDoll from the cached sheet |

The backdrop selects pictures, a solid colour or the host menu because each supplies different pixels.
Pictures replace the window border. Plaques sit below the preview and list. Window buttons sit above the
message. Both use the same control state and push button painter.

A preview needs a sheet only for a stored row. A missing figure uses the empty text. A confirmation can
replace the list or cover it in its own window. A connection over the generator keeps that screen underneath.

## Proof

| test | rules |
|---|---|
| `TestListPageHasNoPainterCallback`, `TestPagePainterNamesNoCharacterFrame` | 1 |
| `TestSaveScreenSharesTheListPageHandlers`, `TestMapChoiceDrawsEachCaptionAtItsOwnButton` | 1 |
| `TestCharacterPageIsTheFullScreenFrame` | 2, 3, 4 |
| `TestMultiplayerPageControlsShowTheirStatesAndSounds`, `TestSecondGeneratorCommandCaptionHover` | 2, 4 |
| `TestCharacterPageIsTheGamesData`, `TestCharacterPageListsTheStoreAndDeletesInTheFirstGame` | 4, 5 |
| `TestSavePageEntryOverwriteAndCancelUseTheSharedPage`, `TestSecondGameLoadPageAsksInTheSameWindow` | 1, 4 |
| `TestFirstGameLoadPageStillAsksInItsBody`, `TestLoadDrawsThroughTheSharedKit` | 1, 4 |

Release witnesses include `TestReleaseMultiplayerOpensTheCharacterList`, `TestReleaseSharedDialogFrames1185`,
`TestReleaseSaveDialogUsesInstalledFontWithoutClipping` and
`TestReleaseSecondGameSavePageWritesSlotsAndLoadPageLoadsThem`.

## Open debt

- none
