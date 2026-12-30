# Mods can bring sharper ground and buildings

## Result

A mod can now bring the ground and the buildings of the map drawn two or four times finer than the game's own.
Players see them once a pixel of the map covers one and a half pixels of the window.
A full HD window reaches that at zoom 1, a smaller one when the player zooms in.
Smoothing, light by the hour, burnt earth, slopes, shadows and clicks work as before.
Long stays on a large map no longer fill memory with pictures of every hour.

## Authority

- Owner: «ставь в параллель». Map pictures at densities 2 and 4 start with a bound on memory.
- DIV-8011: the map may be composed at density 2 or 4 when a mod brings ground or building pictures.
- DIV-4876: the smooth map at a zoom is one picture scaled once onto the window.

## Rules

1. The nine map caches share 256 MiB per view and may exceed it for pictures used in the last 120 map frames.
2. Under pressure the oldest unused pictures go first. Returning to the same light rebuilds a discarded picture.
3. A missing ground tile always shows the same shared fill outside the budget.
4. When daylight changes, only spell sheets with their own palette need new colours.
5. The manifest key takes 1, 2 or 4; absent is 1; any other number is refused by the key's name.
6. At 2 and 4 a mod brings only ground strips and building sheets of the install at the exact size, or is refused.
7. A dense picture never covers the install's path. A later one of ordinary size hides it; a later dense one wins.
8. A map pixel of 1.5 window pixels asks density 2, of 3 density 4, up to the pack and 4096 pixels a side.
9. Pictures that repeat the original's pixels look the same as the original drawn at that density, under every light.
10. When the textures in use pass the limit, the next lower density holds until the zoom or window scale changes.
11. Without such a mod, and in the map editor, the map is drawn as before. A mod of such pictures alone is state-free.
12. A dense building is one texture per frame whatever the light. Its size, place, hits and shadow are the original's.
13. A dense edge sheet takes the palette of the same mod's dense base sheet, else of the base sheet in use.
14. One frame of a sheet is decoded when it is drawn. A picture that cannot be read again leaves the original's.
15. A strip with a clear pixel, or a sheet with other frames or without its palette, is refused by the file.

## Code

| kind | its one builder | change |
|---|---|---|
| Manifest key | `pkg/mod/manifestkeys.go` ManifestKeys | One row, whose numbers the editor offers as choices. |
| Install file | `pkg/mod/files.go` installFileAt | Carries the density and reads itself again. |
| File layer | `pkg/game/modfiles.go` serve | Dense pictures stand beside the served paths. |
| Dense picture | `pkg/game/modpicturestore.go` denseKinds | A row per kind: admission, check, frame. One store of 64 MiB. |
| Sprite sheet | `pkg/formats/spr256/spr256.go` Open | Finds the frames; Decode is every Frame of it. |
| Map density | `pkg/ui/mapdensity.go` mapDensity | The rule, the pressure and the three shaders. |
| Map picture | `pkg/ui/mapdensity.go` drawMapPicture | Every body, object, shadow, sack and spell goes through it. |
| Map textures | `pkg/ui/maptextures.go` uploadMapTexture | Caches eight and nine; trim reports pressure. |

## Proof

| test | rules |
|---|---|
| `TestMapTextureBudget` | 1, 2, 3, 4, 11 |
| `TestMapIsComposedAtTheDensityOfAModsGround` | 8, 9, 10, 11 |
| `TestModGroundPicturesStandBesideTheInstalls` | 6, 7, 11, 15 |
| `TestBuildingsAreDrawnAtTheDensityOfAModsSheets` | 8, 9, 12, 14 |
| `TestModBuildingSheetsStandBesideTheInstalls` | 6, 7, 11, 13, 14, 15 |
| `TestParseManifestRefusals`, `TestWriteManifestPreservesEveryOtherByte` | 5 |
| `TestManifestChoiceOptionsNeverWriteAnUnknownChoiceNumber` | 5 |
| `TestSmoothMapPlacementRule` | 11 |
| `TestGroundPlaceholderKeyIgnoresTint` | 3 |
| `TestShadowMaskCacheHoldsOneEntryPerFrameAcrossTwoHours` | 1 |

Release tests at the release: `TestReleaseMapViewportPaintsInstalledTerrain`,
`TestReleaseSpellPassesComposeInstalledArtAroundShadowsAndBodies`.

## Open debt

- Bodies, trees, sacks and shots at densities 2 and 4.
- A picture of density 2 under a composition at 4 is drawn without smoothing between its own pixels.
