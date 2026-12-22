# The multiplayer screens as the original's

## Result

In the second game Multiplayer opens the original's full-screen character page: the board with the selected
character's gold and counts, its statistics card and figure, the stone column with the rows, and the Accept, Delete,
Rename and Cancel plaques. New Character selected shows empty panels and "No units selected". Rename changes the
name in the file, in the install's code page.

The connection boxes take the original's sizes and inks. Select Connection stands over the generator's last page
after its Accept and over the character page after the page's Accept. Create or Join Game has two lists of nine
framed rows and its buttons clear of the corners.

## Authority

- Owner: «что с графикой? и почему не открывается большой экран после клика на мультиплеер?»
- Owner: the pictures of the original (`1-1` to `1-9`) are the authority for the screens.
- Owner ruling «Multiplayer connection screens»: TCP/IP only; serial and modem are not built.
- R2-ENGINE-1844: the view the Multiplayer button shows has panels at 0,0,160,480, 480,0,640,238 and 160,0,480,480.
- R2-ENGINE-1840: the list holds the character files and a last New Character row.
- DIV-6198: the four counts read from the file; DIV-6199: Rename in a box; DIV-6200: the differences left.

## Rules

1. In the second game, Multiplayer opens the full-screen character page with the rows in the column, no name under them.
2. A character row shows its gold, three counts, statistics card and figure; New Character shows empty panels.
3. Accept, Delete and Cancel stand on the first, second and fourth plaques; Rename on the third, on the same latch.
4. Rename's Ok stores the name in the install's code page, keeps every other byte and selects the row again.
5. Select Connection stands over the generator's page after its Accept and over the character page after the page's.
6. The boxes' words are grey, Select Connection's row and the Games head gold, the TCP/IP prompt at the left.
7. Create or Join Game holds two lists of nine framed rows, its four answers clear of the box corners.
8. The first game keeps its character list window.

## Code

| kind | its one builder | change |
|---|---|---|
| list page and list painter | `pkg/ui/load_draw.go:63` paintPage, `pkg/ui/widgetscroll.go:464` drawListBox | the character frame in place of backdrop, window and buttons; the column's rows as a row look (inks, fill, centred, no well or bar) |
| page buttons | `pkg/ui/load_window.go:173` activateControl, `pkg/ui/save_dialog.go:177` latchID | Rename is a page control on the same latch as Accept, Delete and Cancel |
| character list role | `pkg/ui/savepage.go:265` asCharacterList | places the page on the frame (`pkg/ui/characterframe.go:81`) with the row hint |
| generator panels and description | `pkg/ui/chargen_page.go:710` generatorCommandPanel, `:740` drawGeneratorDoll; `pkg/game/generators/rom2.json` loader, `pkg/game/chargenassets.go:197` | panels shared with the character page; the loader's board, column, rows, counts and words |
| notice window | `pkg/ui/dialog.go:571` shapeNoticeWindow, `:527` layoutNoticeText | window size, framed rows, answer places, inks, left text as data |
| connection boxes | `pkg/ui/connectbox.go:174` connectionDialog, `pkg/ui/listrole.go:281` newCharacter | the boxes' sizes and inks; the Rename stage; the generator page under the boxes |
| character store and name encoder | `pkg/game/characterstore.go:447` characterFiles, `:169` secondCharacterRecord; `pkg/game/savedialog.go:288` encodeSaveLabel | sheet, Rename seam with the name encoded as a save label, Delete in the second game |

## Proof

| test | rules |
|---|---|
| `TestCharacterPageIsTheFullScreenFrame` | 1, 2, 3, 4 |
| `TestInstalledShapeFileEntersWithItsItemsAndSkill` | 4 |
| `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 5, 6, 7 |
| `TestCharacterPageIsTheGamesRow`, `TestCharacterStoreListsEachGamesFolder` | 3, 8 |
| `TestGeneratorDescriptionsShareEveryField`, `TestGeneratorDescriptionsEveryValueIsCited` | 1, 8 |

Release tests at the release: `TestReleaseMultiplayerOpensTheCharacterList`, `TestReleaseMultiplayerRouteSecondGame`.
Frames and the screen-by-screen comparison: `review/story1908-mp-screens/RESULT.md`, `RESULT-2.md`.

## Open debt

- DIV-6200: the Clan field, Select Connection's head and the selected row's bar, the column's scroll ornaments,
  TCP/IP Settings over Select Connection, Create or Join Game's head height, row width and dark Join.
- Rename rewrites the file through the session-end rewrite with the items left out, so sections D and F and A +0x2f
  keep the file's bytes (`pkg/game/characteritems.go:88-130` is not reached). The test proves it for a file of the
  install's shape written by the engine; a file the original wrote is not tested.
- The inn page of each kind was not compared with the single-player inn in this story.
