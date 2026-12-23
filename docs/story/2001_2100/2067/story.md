# Rename in the list row, and the pages after a multiplayer map

## Result

On the second game's character page Rename now edits the clan in the list row itself. Enter stores it and Escape
drops it. After a multiplayer map the game opens the page the original opens: the exit leads to the main menu,
Change Map and a won map lead to the map choice. A player who joined and takes Change Map leaves the host's game and
comes to Create or Join Game; the host plays on.

## Authority

- `R2-ENGINE-5860`: the field over the row, its place, width and keys, the colon and the number.
- `R2-ENGINE-5857`, `R2-ENGINE-1304`: Change Map, Victory and the exit.
- Owner: «мы переносим всю логику мультиплеера ROM2 в ROM1».
- `R2-ENGINE-5613`: a lost link opens the session window.
- Owner: the character page has Rename; the original gets no connection step of its own.

## Rules

1. Rename opens a field over the selected character's row, holding the clan, the part of the name after the bar.
2. While the field is open the row's text is not drawn, and the list and the plaques take nothing.
3. Enter stores the text as the clan and keeps the name's first part; an empty text leaves the name alone.
4. Escape closes the field, stores nothing and leaves the page open.
5. A colon ends the clan; the number after it is stored when it is 1 to 16, else 0. Without a colon it stays.
6. A letter is taken while the text fits the field and the whole name fits the file.
7. Rename changes no other byte of the character file; the row keeps its place, and an unchanged clan is not written.
8. A host or a lone player who takes Change Map, or wins the map, comes to the map choice on its first row.
9. A joined player who takes Change Map, or wins the map, comes to Create or Join Game; the host plays on.
10. The exit to the main menu opens the main menu for every player.
11. When the host leaves or the link is lost, a notice says so and its answer opens Create or Join Game.
12. A living hero is written at every one of these ends. A lost map writes nothing more: his fall wrote him.
13. When the last write failed, or left his things out, a window says so once, and OK opens the page.

## Code

| kind | its one builder | change |
|---|---|---|
| text field of a list page | `pkg/ui/save_dialog.go` typeText, `pkg/ui/load_draw.go` paintPage | the page's name field stands over a row |
| list page | `pkg/ui/save.go` openListPage, `pkg/ui/listrole.go` roles | the character role's page places the field |
| page after a session's map | `pkg/game/mapsession.go` answer, `pkg/ui/flow.go` goNoticeDest | one answer per action and side |
| character file write | `pkg/game/characterstore.go` writeCharacter | the number's byte |
| notice window of a list page | `pkg/ui/widgetnotice.go` dialogRun | shows why a character was not stored whole |
| connection box | `pkg/ui/connectbox.go` connectionDialog | the Rename box is gone |

## Proof

| test | rules |
|---|---|
| `TestRenameEditsTheClanInTheListRow` | 1, 3, 4, 5, 6, 7 |
| `TestCharacterPageIsTheFullScreenFrame` | 1, 2, 3, 4, 7 |
| `TestEachEndOfANetworkGameOpensItsPage` | 8, 9, 10, 11, 12, 13 |
| `TestMultiplayerMapEndWritesTheGainsForTheNextMap` | 8, 10, 12 |
| `TestFirstCharacterFileKeepsTheHeroAfterARestart` | 13 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- `DIV-7062`: nothing in the game reads the stored number, which asks for the player's colour in the original.
- `DIV-6199`: the field's height, font and horizontal place are not in the claim.
- `DIV-5260`: a host's Change Map brings the joined player along; what the original's client shows is unread.
- `DIV-5260`: a joined player who left cannot join again until the host makes a game again.
- Closing the program's window writes the character and shows no refusal: no page follows.
