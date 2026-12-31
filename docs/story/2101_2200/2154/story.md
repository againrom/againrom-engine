# Replace game pictures, sheets and palettes

## Result

In either game a mod can replace a bitmap with a PNG or supply a native sprite sheet, font sheet or palette.
A folder of PNG frames can replace a sheet. The sheet example draws six sizes of ground sack.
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
12. Match the palette byte length and first working decoder (pal.Decode, then pal.DecodeOwnerTables).
13. For .256 and .16a folders require frame_000.png onward, exact count and sizes, and no subfolders.
14. A .256 takes clear or opaque pixels. A .16a keeps zero clear and rounds positive alpha to 1/16 through 16/16.
15. Equal-count base and edge sheets need two folders in one mod. Share up to 256 painted RGB colours per sheet or pair.
16. Keep .16 fonts, palette-less .256 sheets and .256 sheets under graphics/units/ and graphics/projectiles/ native.
17. Files shows the folder and refuses a native import over it. Packing keeps the frames. Pictures stay state-free.
18. Export edges through the matching base palette. Coverage export keeps straight RGB and the alpha from Resolve.
19. Of the human.pal files under graphics/units/ only humans/human.pal supplies player colours.

## Code

| kind | its one builder | change |
|---|---|---|
| Install address | `pkg/mod/files.go` InstallAddress | readInstallFiles groups drawings in InstallFile.Frames under the path admitted by dataKinds. |
| File layer | `pkg/game/modfiles.go` serveInstallFiles | Check native bytes against the install. Pack folders with packSheetFolders before serving. |
| Mod picture | `pkg/game/modpicture.go` decodeModPicture | Apply replacementSize to bitmaps and frames. Check palettes and sheets with sheetLayout and decodeInstallSheet. |
| Bitmap | `pkg/formats/bmp` Encode | Write both depths. GroupStripPath identifies tile strips. |
| Editor import | `pkg/game/modassetimport.go` importModFiles | Switch bitmap formats together. Reject a sheet import over a folder. |
| Frame indexing | `pkg/formats/sprpack` index | Use spr256.BuildPalette and write both formats through pal.EncodeEntries. |
| Edge name | `pkg/data/sprite.go` SheetNeighbours | Derive candidates from spritePath and overlayPath for export and play. |
| Coverage | `pkg/formats/spr16` EncodeA | Write skips and literals. NRGBA exports the palette RGB at Resolve coverage. |

## Proof

| test | rules |
|---|---|
| `TestInstallFilesTakeTheInstallLanguageOverCommon`, `TestInstallFilesRefuseWhatTheGameCannotUse` | 1, 2, 9, 13 |
| `TestInstallFileDraftsGoOverTheFolder` | 1, 2, 17 |
| `TestModPictureMustDecodeAsTheInstallsAtItsSize` | 3 |
| `TestInstallPNGUsesMaskIndicesOrStripColours`, `TestTerrainPageModSavesPublishesAndPlays` | 2, 4, 5, 6 |
| `TestFilesPageImportsByTheRulesTheGameServesBy` | 1, 7, 9, 10, 17 |
| `TestInstallSheetsKeepFramesAndPalettes` | 8, 9, 10, 11, 12, 19 |
| `TestInstallFilesAndTheStateFreeMods`, `TestCheckTakesAModsInstallFilesAndRefusesWhatTheGameCannotUse` | 2, 8, 9, 17 |
| `TestInstallSheetFolders` | 13, 14, 15, 16, 17 |
| `TestPackedModReadsAsItsFolder` | 17 |
| `TestDecodeAMultiFrame` | 14 |
| `TestSheetExportColoursAndCoverage` | 14, 15, 18 |

Release tests at the release

- `TestReleaseModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseSecondModInstallFilesDrawPlayAndPrintTheModsFiles`
- `TestReleaseModInstallFilesSaveLoadsWithoutAStateFreeMod`

## Open debt

- Verify the sack and its edge in both games with the sheet example enabled, loose and packed.
