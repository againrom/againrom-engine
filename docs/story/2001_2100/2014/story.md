# The map editor shows pictures where it asks for a face, a body or a tavern figure

## Result

On the Characters page the Face field is a strip of pictures, each with its number: the
game's own faces and the mod's dolls. A press on a picture chooses it, so a character takes
a mod doll by its face number. On the Bodies page each weapon's body is chosen from pictures
of the bodies, and one plain sentence says what a weapon body is. The tavern figure of a
speaker is a strip across the page with arrows when the pictures do not fit.

## Authority

- Owner, editor feedback 1218 item 4: «нужно понимание и показ картинки»; item 7: «никаких картинок».
- Owner, item 11: «фигуры в таверне должны быть пикером картинок»; item 13: a doll is assigned to a character.
- The editor layout is the project's own; no divergence row.

## Rules

1. A Face field shows the game's faces and the mod's dolls as pictures with numbers; the chosen one is pressed in.
2. A press on a picture sets the field as the drop-down did; a doll is assigned by its face number.
3. A weapon's body field shows each body's standing picture, from the install or from the mod.
4. The Bodies page states what a weapon body is in one sentence.
5. The tavern figure field is one strip of the sheets the tavern draws, None included.
6. A strip that does not fit shows two arrows and scrolls by them; it opens on the chosen picture.

## Code

| kind | its one builder | change |
|---|---|---|
| picture picker | `pkg/ui/editorstrip.go` stripRow, stripCells | one strip row kind, set by the field's Strip flag; its cells are painted by drawGridCell |
| picture cell | `pkg/ui/editorpopup.go` drawGridCell | the grid's cell painter, now also the strip's |
| picture loader | `pkg/game/mapeditorpickpictures.go` pickPicture | body and tavern pictures through the sheet and tavern loaders |

## Proof

| test | rules |
|---|---|
| `TestStripCellsFitOrScroll` | 5, 6 |
| `TestStripRowOpensOnTheChosenCell` | 6 |
| `TestModCharactersPageWritesNamesFacesAndGameEdits` | 1, 2 |
| `TestModBodiesPageAddsBodiesAndGivesWeaponsTheirBody` | 3, 4 |

No install test.

## Open debt

- Wheel scroll and keyboard steps over a strip, and a strip in the object window: none yet.
