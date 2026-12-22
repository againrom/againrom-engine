# A mod adds a paper doll from a picture

## Result

A mod adds a paper doll from a PNG, the way a speaker is added from a picture.
The mod's dolls file names a figure folder, a face number from 64 to 127 and a picture.
A character of the mod that names that face is drawn with the doll in play, in a loaded game and in the editor.
Worn layers are drawn over it. The editor's Dolls page adds, edits and removes a doll from a PNG.

## Authority

- Owner: «Мы умеем добавлять говорящих картинкой. Нужно то же самое и куклу.»

## Rules

1. A doll takes figure, face 64 to 127 and picture; a figure and face stand once per file.
2. The picture is 160 by 240, each pixel clear or opaque, at most 256 colours; another picture is refused.
3. The doll is served as the base sheet of its figure and face; a face the install carries is refused.
4. A doll is mod data, not save state: SAV and SAVX are unchanged.
5. The Dolls page adds a doll at the first free face, refuses a taken face, and removes a doll with its picture.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `dolls` row, `pkg/mod/kinds.go` | one row, own layer, as speakers |
| picture decode | `encodeDollSheet`, `pkg/game/moddolls.go` | size, clear or opaque, palette rule |
| doll builder | `composeFigure`, `pkg/game/inventory.go` | unchanged; it reads the served sheet |
| file serve | `modFiles.serveBytes`, `pkg/game/modfiles.go` | `setModDolls` serves the sheet |
| file picker | `modAssets` row, `modAssetDraft` | the import takes a doll PNG; the Dolls page add and picture fields pick it |
| editor page | `dollsRows`, `pkg/game/mapeditormoddolls.go` | one page through `rowsPage`: add, figure, face, picture, remove |

## Proof

| test | rules |
|---|---|
| `TestDollsFileReadsWritesAndRefuses`, `./pkg/mod` | 1 |
| `TestModDollIsReadByTheDollBuilder`, `./pkg/game` | 2, 3 |
| `TestModSpeakersPageEditsSpeakers` (doll steps), `./pkg/game` | 5 |
| SAV and SAVX code untouched | 4 |

## Open debt

- Character generation offers no mod doll face; a mod character names it in its characters file.
- The kind has no merge: two mods serving one figure and face are decided by the file layer.
