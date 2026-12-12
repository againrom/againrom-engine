# The original's connection boxes stand between the character and the map choice

## Result

In both games Accept on a multiplayer character, an existing one or one just made, opens Select Connection for
Multiplayer Game over the character page, in the original's frame and its dialogs words, with the one TCP/IP row.
Ok opens TCP/IP Settings with the original's prompt and an address field that keeps its text for the run; Ok opens
Create or Join Game with empty Games and Players lists. Create opens the multiplayer map choice and everything after
it as before; Games and Join do nothing yet. Cancel or Escape goes one box back, and from the first box to the page.

## Authority

- Owner: «сейчас самое важное это create»; on the original's connection screens with Create leading to the map
  choice and Join inactive: «делаем»; «всякие modem и serial нам нет нужды поддерживать».
- Owner run of the EN second game (review folder mp-inn-owner, «Start flow»): three DirectPlay rows; TCP/IP
  Settings with one address field; Create or Join Game with Games and Players lists and Games, Join, Create, Cancel.
- `R2-ENGINE-1845`, `MENU-169`, `MENU-170`, `MENU-171`: Select Connection follows the character page's Accept and
  its Cancel returns to that page; the protocol's views follow Ok. First-game claims settle no second-game rule.
- DIV-5196, rewritten: the boxes are built without transport; serial and modem are absent; Games and Join inert.

## Rules

1. Accept on a character row opens Select Connection over the character page with the TCP/IP row and Ok, Cancel.
2. Accept on the new character's last page shows the page with its row selected and Select Connection over it.
3. Ok in Select Connection opens TCP/IP Settings: title, prompt, one address field, Ok, Cancel.
4. The field takes printable characters without spaces and keeps its text for the run; nothing reads it yet.
5. Ok in TCP/IP Settings opens Create or Join Game: empty Games and Players lists; Games, Join, Create, Cancel.
6. Create, or Enter there, opens the character's map choice; the map choice and the map entry are unchanged.
7. Games and Join change nothing.
8. Cancel or Escape goes one box back; from Select Connection to the character page with the row kept.
9. The boxes' titles, prompt, heads and buttons are the install's dialogs table lines of both games.

## Code

| kind | its one builder | change |
|---|---|---|
| popup box (notice window) | `pkg/ui/dialog.go:453` layoutNoticeWindow, `:495` layoutNoticeText | list heads, a text window's title and field |
| popup input | `pkg/ui/widgetnotice.go:159` dialogRun.step | Enter takes the Default answer, zero as before |
| list control | `pkg/ui/widgetscroll.go:325` newListBox, `pkg/ui/dialog.go:536` splitNoticeLists | the list split as data |
| text field | `pkg/ui/widgetkit/editortextmodel.go:34` EditText, `pkg/ui/widgetedit.go:47` drawEditField | used as is |
| multiplayer page sequence | `pkg/ui/listrole.go:252` acceptCharacter, `:280` newCharacter, `:311` chooseCharacterMap | box steps |
| connection boxes | `pkg/ui/connectbox.go:116` connectionDialog, `:157` answerConnection | the three boxes as data |
| install words | `pkg/game/load_window.go:47` connectionWordsOf | dialogs table lines, as the Load page's words |
| page window slot | `pkg/ui/load_window.go:329` stepPage, `pkg/ui/flow.go` Escape | the box owns the page's input |

## Proof

| test | rules |
|---|---|
| `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestConnectionWordsAreTheDialogsTableLines` | 9 |
| `TestCharacterRowEntersAMultiplayerMapWithTheStoredCharacter` | 1, 5, 6 |
| `TestNewCharacterIsGeneratedStoredAndListed` | 2, 8 |

Release tests at the release: `TestReleaseMultiplayerRouteFirstGame`, `TestReleaseMultiplayerRouteSecondGame`,
`TestReleaseMultiplayerOpensTheCharacterList`. Evidence: review folder story1905-mp-connect-create, RESULT.md.

## Open debt

- Games, Join, the two lists and the address wait for network transport, multiplayer milestone 2 (DIV-5196).
- The map choice's columns, chat and players list differ from the original's; RESULT.md names them.
