# The first game saves through a list of titles

## Result

Save Game in the first game now shows your saves as a list of titles, as the original does.
The first row makes a new save. A chosen row puts its title into the field, where you may change it.
The game asks before it replaces a save, and asks before it deletes one.
The former window of files and folders is gone from the game.

## Authority

- Owner: «A list, but with a question before an overwrite».
- `MENU-472`: the Empty Slot row, the new file's number, the title field, the equal title, the Delete question.
- `MENU-121`, `MENU-126`, `SESS-296`: the list, the name box, the look of the rows and the buttons.
- `MENU-144`, `MENU-369`: a press on an empty row; Backspace in the title.
- DIV-7174, DIV-7175, DIV-7176: the question, the places not read, the saves shown.

## Rules

1. When Save Game opens, row 0 is the install's Empty Slot text, the title is empty and Ok is off.
2. When a row is chosen, the field takes its title; row 0 empties the field.
3. When Ok is pressed on row 0 with a new title, a new save takes the lowest free number from 0.
4. When the title equals listed ones, the chosen one of them is the target, else the first.
5. When a save would be replaced, the game asks first; No, Esc and Enter keep the file, the title and the row.
6. When a save with a file name of its own is replaced, it keeps that name.
7. When Delete is pressed on a save, the install's question with its title comes first; row 0 deletes nothing.
8. When a scenario saves without a mouse, it goes through the same list and question.
9. When the list opens, quick saves, timed saves and the restart save are left out; the Load list shows them.

## Code

| kind | its one builder | change |
|---|---|---|
| save page | `savePageWords.savePage` in `pkg/game/savepages.go` | both games are data of it |
| page rules | `NewSavePage` in `pkg/ui/savepage.go` | a slot list row that asks before an overwrite |
| page question | `PageConfirm.question` in `pkg/ui/savepage.go` | the overwrite question beside the delete one |
| new file name | `numberedSaveSlot` in `pkg/game/savepages.go` | shared by both games |

## Proof

| test | rules |
|---|---|
| `TestFirstGameSaveListNumbersNewFilesAndAsksBeforeOverwrite` | 1, 2, 3, 4, 5, 6, 7, 8, 9 |
| `TestReleaseFirstGameSaveListShowsInstalledWords` | 1, 5, 7 |

Release tests at the release: `TestReleaseFirstGameSaveListShowsInstalledWords`.

## Open debt

- The former window also opened other folders and let the player name the file; the list does neither.
  A save in another folder is reached by starting the game with it: the starter's Saves folder or `-saves`.
- The first game's Load window still asks its Delete with its own text in the page; `MENU-472` gives it this question.
- The file window's page is left only for an app without an install and its tests; its removal is a cleanup of its own.
- DIV-7175 waits for a read of the Save dialog's button places.
