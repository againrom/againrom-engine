# Tab, focus, Enter and the press sound are one rule in the windows

## Result

In both games Tab goes to the next button of a window that can act, and Shift+Tab to the one before.
Enter presses the marked button; over a list or a line of text it does what the window says, mostly Ok.
A button clicks when you press it; letting go, Enter and letter keys make no click.
The question boxes, the film list and the help panel now mark the button that has the focus.
The town, the documents and the main menu follow the same rules of the pointer and keep their own sounds.

Escape closes what it closed before, and no control has moved.

## Authority

- Owner: the windows differ from each other here; make them one.
- `MENU-501`, `R2-ENGINE-5966`, `R2-ENGINE-1305`: Tab goes in the order the controls were added, past disabled ones.
- `R2-ENGINE-5966`, `MENU-588`: the pointer over a control gives it the focus.
- `TOWN-548` (High / Medium), `R2-ENGINE-3933`, `DIALOGUE-080`: a press asks for the click, a release for none.
- `R2-ENGINE-6358`, `R2-ENGINE-5742`, `MENU-093`: the amount window; its arrows walk too, Enter on Cancel cancels.
- `FAME-029`, `FAME-031`, `MENU-533`, `R2-ENGINE-6061`: the hall of fame acts at any release and has its own sound.
- `MENU-550` (Medium), `MENU-554`, `R2-ENGINE-3932`: the character page has no Tab and its own sounds.
- `MENU-078`: the arrows of the help panel move the text; Enter closes it from either focus.
- `TOWN-355`: in town Tab is the mode key of the hero's pane.
- `MENU-532`, `R2-ENGINE-6064`, `MENU-364`: the main menu's own sound, on a locked button too; a drag takes a button.
- `R2-ENGINE-6354`, `MENU-434`, `MENU-594`, `R2-ENGINE-6444`: the documents act at any release and are silent.
- `TOWN-480`, `TOWN-547`: a tip's box acts at the press and is silent, its Close clicks.
- `MENU-340`, `TAVERN-BUTTON-020`, `SHOP-356`: which controls refuse the second press of a double click.
- `SHOP-SOUND-136`, `SHOP-SOUND-139`, `TOWN-549`: sounds of the shop, of the pane and of the square.

## Rules

1. When Tab is pressed, the focus goes to the next live control and round the end; Shift+Tab goes back.
2. When a control is disabled or hidden, the walk passes it over and a press on it takes nothing and is silent.
3. When Enter is pressed, the focused button acts; with a list or a text focused, the window's Enter control acts.
4. When a button takes a press, it asks for the common click once; its release and the keys ask for none.
5. When a claim gives a window another sound, or none, that is the window's data: hall, main menu, rooms, shop.
6. When the pointer moves over a live control or presses it, it has the focus; a resting pointer gives none.
7. When a press begins on one button, only a release over it acts; the hall and the documents state another rule.
8. When a page of the amount window's kind lets the arrows walk, a focused line of text keeps Left and Right.
9. When a dialogue shows a page button, its press clicks in a mission as in a town.
10. When a dialogue shows replies, Tab walks them as the arrows do.
11. When the character page is open, Tab does nothing; in a town it stays the mode key of the pane.
12. When a control acts at the press (a cell, a tip's box, a shop's arrow), its release does nothing.
13. When a slider or a tip's Close is pressed, it clicks at once in both games.
14. When a row of a plain list is clicked, the press and the release must be on that row.
15. When a text or a list hears a key, it takes the focus: the address, the amount, the films, the files.
16. When a line of text or a list is pressed, it is silent.

## Code

| kind | its one builder | change |
|---|---|---|
| controls of a window | `pkg/ui/windowcontrols.go` windowSpec, windowRun | new; the walk, the press, the sound and Enter |
| notice and question window | `pkg/ui/widgetnotice.go` dialogRun, stepDialog | its answers are controls; it marks the focus |
| page with a list of files | `pkg/ui/save_dialog.go` walkPage | the walk; a role states that it has no Tab |
| settings page | `pkg/ui/settingspage.go` settingsWindow | the walk and the press |
| outcome, amount, ending, film, menu, documents, tips | the file of each window | state their controls; own loops deleted |
| room of the town | `pkg/ui/townpointer.go` townSurfaceWindow, shopWindow, townSquareWindow | the control under the pointer as data |
| guard of the press latch | `internal/archtest/widgetkit.go` | the new state counts as the latch |

## Proof

| test | rules |
|---|---|
| `TestWindowsShareTabPressAndEnter` | 1, 2, 3, 4, 6, 7, 15, 16 |
| `TestWindowsReadTabThroughOneWalk` | 1, 11 |
| `TestTownTipSameFrameClickActsOnItsControl` | 4, 12, 13 |
| `TestAppDispatch` | 14 |
| `TestSelectionAndCompose` | 5 |
| `TestTownDialoguePagePressRequestsClick01` | 9 |
| `TestCommonActivationPrecedesActionAndOptionsActionSevenTestsSword` | 4 |
| `TestSavePageRowsCarryWheelAndSound` | 5 |
| `TestPurseEditorActionClickAndFocusRing` | 1, 3, 8 |
| `TestSaveDialogTabSkipsFormatSelector` | 1 |
| `TestReplyDownThenEnterChoosesTheLitReply` | 10 |

Release tests at the release: none.

## Open debt

- `DIV-7377`: in the first game a press on a disabled button clicks too; here it is silent.
- `DIV-7378`: the click of a slider and of the second game's Close is not read in the originals.
- The releases of the hall and of the documents have no new test.
- A quick second click on the next page of an outcome is dropped. `MENU-340` reads one button; that it holds
  from one window to the next is an inference: the double click goes by time and place.
- The mission's pane and panels, the world map, the generator pages and the map editor keep their own pointer code.
