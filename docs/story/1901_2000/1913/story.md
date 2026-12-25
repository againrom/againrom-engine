# The multiplayer screens' buttons press, grey out and sound as the second game's other screens

## Result

The Inn's three plaques now show their pressed picture while the mouse button holds them, on the campaign Inn and
on a map Inn in a multiplayer game. Exit on a map Inn now plays the leave sound when it acts, as the campaign Inn's
does. A plaque that cannot act, such as Get with no quest card chosen, no longer brightens and takes no press.

On the character page, Delete and Rename grey out on the New Character row. In Create or Join Game, Games and Join
grey out and take no press. Every other control of these screens already pressed and sounded as its kind does.

## Authority

- Owner: «Анимации на кнопках и звуки во всех местах новых экранов тоже проверьте и реализуйте».
- R2-ENGINE-246: the Inn's right child, its three plaques and their off and on pictures.
- R2-ENGINE-687: the right child requests Out when its hit test returns 2 (Exit); seat selection requests Helper.
- R2-ENGINE-3787: a map Inn opens the same Inn page. R2-ENGINE-1306: a shared click sound is Unknown.
- DIV-5196: Games and Join have no transport. DIV-6243: what no claim states, built as the same kind is built.

## Rules

1. While a press holds an Inn plaque that can act and the pointer stays on it, the plaque shows its on picture.
2. When Exit of an Inn acts, on its release over the plaque, it requests the leave sound; a press alone requests none.
3. An Inn plaque that cannot act takes no press and does not brighten; Get and About quest request no sound.
4. Choosing a quest card or a reward cell requests the seat grid's selection sound.
5. On the New Character row the character page draws Delete and Rename disabled and they take no press.
6. Create or Join Game draws Games and Join disabled and refuses their press; Create and Cancel press as before.
7. The character page and the connection boxes request no control sound, as the second game's Load page does.

## Code

| kind | its one builder | change |
|---|---|---|
| push button | `pkg/ui/widgetbutton.go:194` drawPushButton | used as is: hover, pressed and disabled states |
| room page plaques | `pkg/game/roompageview.go:383` buildRoomPage panel | a plaque whose target cannot act is disabled |
| room page press | `pkg/game/secondtown.go:390` TownSquarePress, `pkg/ui/app.go:3044` | the held plaque |
| inn page action | `pkg/game/inn.go:495` innAction Exit | the leave sound also on a map Inn |
| command panel | `pkg/ui/chargen_page.go:734` generatorCommandPanel | disabled plaques as data from the page |
| notice answers | `pkg/ui/dialog.go:308` paintDialog, `pkg/ui/widgetnotice.go:159` step | `AnswersOff` draws and refuses |
| connection boxes | `pkg/ui/connectbox.go:174` connectionDialog | Games and Join off |

## Proof

| test | rules |
|---|---|
| `TestSessionInnControlsShowTheirPressAndSound` | 1, 2, 3, 4 |
| `TestMultiplayerPageControlsShowTheirStatesAndSounds` | 5, 6, 7 |
| `TestSecondInnRequestsItsRoomSounds`, `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 2, 6 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`.
Census and evidence: the review folder story1913-mp-screen-feedback, `RESULT.md`.

## Open debt

- DIV-6243: Exit's sound edge (press or release), the sounds of Get, About quest and the pages' controls, and the
  disabled looks wait on research.
