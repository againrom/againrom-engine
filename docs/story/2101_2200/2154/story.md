# Replace a game bitmap with a PNG

## Result

A mod author can replace a game bitmap with a PNG of the same size in either game.
The map editor accepts both formats and can undo the switch in one step.
The game checks mask colours so that a reordered palette keeps the right clickable areas.
The Hall of Fame example frames pale parchment with gold stars and shows the OK
button as a red wax seal.

## Authority

- Owner direction for this slice
  A mod can replace pictures at their original size by following the game's folder structure.
  The new input format is optional. The ordinary launch and the save format stay unchanged.

## Rules

1. A PNG stands for the BMP of the same name. The install's own PNG entries stay off the Files page.
2. One file per address and language is allowed. A language beats common and the usual mod order applies.
3. Check PNG size before reading pixels. Serve a matching BMP unchanged and draw a 24-bit replacement over black.
4. An 8-bit mask, dirt or path map needs exact opaque colours from the installed table.
5. For duplicate colours use the sole used index, the first if unused, and refuse multiple used indices.
6. Tile strips accept up to 256 opaque colours and keep indexed PNG tables and indices, including for added groups.
7. Files keeps the chosen format and removes its alternative in one undo step within the chosen language.
8. A picture alone leaves a mod out of the save mark. A missing BMP refusal names both paths.

## Code

| kind | its one builder | change |
|---|---|---|
| Install address | `pkg/mod/files.go` InstallAddress | Resolve the picture name for the folder, drafts and editor. |
| Mod file tree | `pkg/mod/kinds.go` dataKinds | Admit both extensions. |
| File layer | `pkg/game/modfiles.go` serveInstallFiles | Check pictures against the install and serve native bytes. |
| Mod picture | `pkg/game/modpicture.go` decodeModPicture | Apply the size, backing and exact index rules. |
| Bitmap | `pkg/formats/bmp/encode.go` Encode | Write both depths with one header and row layout. |
| Tile strip | `pkg/render/terrain/tileset.go` GroupStripPath | Recognise tile addresses separately from dirt. |
| Editor import | `pkg/game/modassetimport.go` importModFiles | Draft both changes together. |

## Proof

| test | rules |
|---|---|
| `TestInstallFilesTakeTheInstallLanguageOverCommon` | 1, 2 |
| `TestInstallFilesRefuseWhatTheGameCannotUse` | 2 |
| `TestInstallFileDraftsGoOverTheFolder` | 1, 2 |
| `TestModPictureMustDecodeAsTheInstallsAtItsSize` | 3 |
| `TestInstallPNGUsesMaskIndicesOrStripColours` | 2, 4, 5, 6 |
| `TestTerrainPageModSavesPublishesAndPlays` | 6 |
| `TestFilesPageImportsByTheRulesTheGameServesBy` | 1, 7 |
| `TestCheckTakesAModsInstallFilesAndRefusesWhatTheGameCannotUse` | 2, 8 |

Release tests at the release

- `TestReleaseModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseSecondModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseModInstallFilesSaveLoadsWithoutAStateFreeMod`

## Open debt

- Slice 2 covers native sheets in .256, .16a and .16 formats.
- Slice 3 covers frame folders.
