# Windows of a mod with every control

## Result

A mod window can set controls side by side and show a hero's portrait, worn things, pack and spell book.
It takes a line of text, a typed number, a choice from a list or radio buttons, and any of them can carry a hint.
A dialogue no longer closes the window for good, and a button with no room on screen moves to the game menu.
The new card example is a whole window of a hero in one short script, in both games.

## Authority

- Owner: «Делай остальны 5 для модов», on the accepted project of windows and buttons.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен, особенно если это унифицирует создание UI».
- DIV-7882 and DIV-7883 cover buttons and windows in both games.

## Rules

1. A row sets its children side by side; one with no room goes under them. A row in a row makes a column.
2. Items, spells and the portrait are those of the own bound hero, in the order of the inventory and the book.
3. A number, a drop-down and a radio group send the order of the settings page. A text field stays local.
4. Tab closes an open list and walks every control, scrolling to it; arrows move within a group or a row.
5. Escape or a right click closes an open list or undoes a typed edit first, then closes the window.
6. A dialogue or an outcome hides a map window and gives it back to the same mission and hero.
7. A map button with no room is listed in the game menu; a shortened caption has a hint.
8. An order dropped at its step keeps the old value and says so.
9. A page of a screens file is static text and takes none of the new controls.
10. The body cuts what does not fit and scrolls; no control of a window covers its way out.
11. Focus and typed text stay with their control when the rows change; a hovering pointer does not take an edit.
12. A lawful typed number is kept on Enter, lost focus and the close button; Escape drops it; steps count from it.

## Code

| kind | its one builder | change |
|---|---|---|
| script calls | `modrt.pageCall`, `loader.bindPages` | new rows, `v.items`, `v.book`, lists of rows |
| page rows | `App.viewLines`, `viewControls` | columns of one line, edits, choices, cells |
| page input | `settingsPage`, `stepSettingsPage`, `walkView` | clipped body, focus by control, edit commit |
| cells | `drawWornCells`, `bookLook.spell`, `drawInventoryCell` | used by the window |
| drop-down | `App.choiceDrop` | one for the settings page and a script window |
| hero gear | `mapWorld.gearSubjectOf`, `selectedSpellbook` | one subject for the inventory and the window |
| map buttons | `Viewer.modPlaceRect`, `flow.modScreenIndexes` | roomless entries in the game menu |

## Proof

| test | rules |
|---|---|
| `TestTheCardExampleShowsOnlyTheBoundHeroesGear` | 1, 2, 3 |
| `TestTheControlsOfAModWindow` | 1, 3, 4, 5, 6, 7, 10, 11, 12 |
| `TestAWindowReadsAndChangesLiveSettings` | 2, 3, 8 |
| `TestScriptAndFileShareRowsAndHits` | 9 |

Release tests at the release: `TestReleaseModPageFromFileUsesSettingsWindow`,
`TestReleaseModScreenInGameMenuRowOpensTheScreen`, `TestReleaseModScreenMainMenuEntryOpensTheScreenAndBackReturns`.

## Open debt

- No places in the town, shop, tavern, school or on the world map (story 2121).
- No cells of weapon sets (story 2122); the item row already holds two cells.
- A radio group holds at most 10 choices.
