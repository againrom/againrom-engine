# Replace game pictures, sheets and palettes

## Result

In either game a mod can replace a bitmap with a PNG or supply a native sprite sheet, font sheet or palette.
A recoloured body can keep its sheet and use a new colour table.
The map editor checks the replacement and can undo a format switch in one step.
The game checks mask colours so that a reordered palette keeps the right clickable areas.

## Authority

- Owner direction
  A mod can replace pictures at their original size by following the game's folder structure.
  A recoloured body may keep its native sheet and palette. The ordinary launch and the save format stay unchanged.

## Rules

1. A PNG stands for the BMP of the same name. The install's own PNG entries stay off the Files page.
2. One file per address and language is allowed. A language beats common and the usual mod order applies.
3. Check PNG size before reading pixels. Serve a matching BMP unchanged and draw a 24-bit replacement over black.
4. An 8-bit mask, dirt or path map needs exact opaque colours from the installed table.
5. For duplicate colours use the sole used index, the first if unused, and refuse multiple used indices.
6. Tile strips accept up to 256 opaque colours and keep indexed PNG tables and indices, including for added groups.
7. Files keeps the chosen format and removes its alternative in one undo step within the chosen language.
8. A picture alone leaves a mod out of the save mark. A missing BMP refusal names both paths.
9. Files takes .256, .16a, .16 and .pal at the same extension. The game serves the checked bytes unchanged.
10. Sheets must decode with the same frame count and sizes. Extra bytes before the trailer are allowed.
11. Refuse an empty installed sheet or a change to the presence of a built-in .256 palette.
12. A palette must match the installed file in byte length and decode with the first decoder that reads that file.

## Code

| kind | its one builder | change |
|---|---|---|
| Install address | `pkg/mod/files.go` InstallAddress | Resolve the picture name for the folder, drafts and editor. |
| Mod file tree | `pkg/mod/kinds.go` dataKinds | Admit bitmaps, sheets and palettes as pictures. |
| File layer | `pkg/game/modfiles.go` serveInstallFiles | Check pictures against the install and serve native bytes. |
| Mod picture | `pkg/game/modpicture.go` decodeModPicture | Apply replacementSize to bitmaps and frames. Check palette formats. |
| Sheet | `pkg/game/statics.go` decodeInstallSheet | Read indexed and coverage sheets. Use spr16.DecodeG for font sheets. |
| Bitmap | `pkg/formats/bmp/encode.go` Encode | Write both depths with one header and row layout. |
| Tile strip | `pkg/render/terrain/tileset.go` GroupStripPath | Recognise tile addresses separately from dirt. |
| Editor import | `pkg/game/modassetimport.go` importModFiles | Draft both changes together. |

## Proof

| test | rules |
|---|---|
| `TestInstallFilesTakeTheInstallLanguageOverCommon` | 1, 2 |
| `TestInstallFilesRefuseWhatTheGameCannotUse` | 2, 9 |
| `TestInstallFileDraftsGoOverTheFolder` | 1, 2 |
| `TestModPictureMustDecodeAsTheInstallsAtItsSize` | 3 |
| `TestInstallPNGUsesMaskIndicesOrStripColours` | 2, 4, 5, 6 |
| `TestTerrainPageModSavesPublishesAndPlays` | 6 |
| `TestFilesPageImportsByTheRulesTheGameServesBy` | 1, 7, 9, 10 |
| `TestInstallSheetsKeepFramesAndPalettes` | 8, 9, 10, 11, 12 |
| `TestInstallFilesAndTheStateFreeMods` | 8 |
| `TestCheckTakesAModsInstallFilesAndRefusesWhatTheGameCannotUse` | 2, 8, 9 |

Release tests at the release

- `TestReleaseModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseSecondModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseModInstallFilesSaveLoadsWithoutAStateFreeMod`

## Open debt

- Slice 3 covers frame folders.
