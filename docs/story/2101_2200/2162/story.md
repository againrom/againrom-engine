# A small button for the pages of a mod and for the corner of the character pane

## Result

A mod can show a small square button with the picture of an item, or with a picture of its own.
The button can have several states, each with its own picture and hint, and it can switch a setting by itself.
Any button of a mod can be switched off, and its hint then says why.
One such button can stand in the top right corner of the character pane during a mission, in both games.
When several mods want the corner, a right click shows the next one.

## Authority

- Owner: The small button is one element for pages, windows and rooms; the corner is a place that takes only it.
- Owner: Its size is 32 by 32 everywhere, and a picture with transparent pixels lies on the tile.
- Owner: style="small" is the one word for it, and ui.icon the one short form.
- Owner: A press of the corner does what a press on a page of a mod in a mission does.
- DIV-8035: the corner of the character pane shows a button where the original has the eye.

## Rules

1. A small button is 32 by 32 pixels on a page, in a row, in a panel of a room and in the corner.
2. It has an icon: an item of the game or of a mod, or a picture of the mod of exactly that size.
3. The picture of an item is drawn whole inside the frame of the tile. An opaque picture of a mod hides the tile.
4. The label is never drawn: it is the first line of the hint.
5. Two to eight states have one icon each. A number of the script says which one shows.
6. A button bound to a yes-or-no setting or a choice has an icon for each value, and a press sets the next value.
7. While a changed setting or a press waits for its step, the button stays pressed in.
8. A button that is off takes no press, no key and no focus, and its hint ends with the reason.
9. The check names file and line of a wrong icon, count, setting or argument, and of an item without a picture.
10. The corner shows one button on the character pane at every size of a mission.
11. The first entry in the order of the mods shows. A right click shows the next, and the hint names it.
12. An entry for a hero shows only while one selected hero of the player fits it.
13. A press in the corner may open a page of the mod that stands at another place of the map.
14. The shortcut of an entry presses its button.
15. A script of the corner that fails says so once and shows no button.
16. An armed order, a held item and a drag go past the corner as past the other buttons of mods.
17. A game without such an entry draws, plays and saves as before.
18. The short form has no behaviour of its own. A refusal begins with the call the author wrote.
19. A town entry and a command of a room cannot be small.

## Code

| kind | its one builder | change |
|---|---|---|
| a control of a page | `pkg/modrt/pages.go` pageCall, `pkg/modrt/smallbutton.go` faces | Read icon, state, setting and off |
| short forms of calls | `pkg/modrt/shortform.go` shortForms | One row for the run and the check |
| the check of scripts | `pkg/modrt/pagecheck.go`, `pkg/modrt/smallbutton.go` buttonCheck | Refuse the same faults with file and line |
| pictures of a mod | `pkg/modrt/pages.go` bindPages | The one loader also reads the button pictures |
| kinds of files | `pkg/mod/kinds.go` | One row for the button pictures |
| the small button | `pkg/ui/widgetsmall.go` smallButton | The one painter, hint and press, for the page and the corner |
| places on the map | `pkg/ui/modmap.go` mapPlaces | A table of name, rectangle and size; the corner is a row |
| the corner | `pkg/ui/modcorner.go` | Fill, choose, press and hint; a layer over the character pane |
| a press of an entry | `pkg/ui/modpages.go` pressEntry | One way for a page and the corner |

## Proof

| test | rules |
|---|---|
| `TestTheSmallButtonOfAScript` | 2, 5, 6, 8, 9, 18, 19 |
| `TestTheCornerOfThePaneTakesASmallButton` | 1, 3, 4, 6, 7, 8, 10, 11, 12, 13, 14, 15 |
| `TestTenPanelEntriesShareOneButton` | 16, 17 |
| `TestFixedTreeEveryKindPacksAndKeepsBytesAndDigest` | 2 |
| `TestMapPressWaitsThroughSaveAndAnswers` | 7 |

Release tests at the release: none.

## Open debt

- Pictures of a mod at 64 and 128 pixels are not taken yet.
