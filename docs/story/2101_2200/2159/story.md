# Mods can bring sharper ground

## Result

A mod can now bring the ground of the map drawn two or four times finer than the game's own.
Players see it once a pixel of the map covers one and a half pixels of the window.
A full HD window reaches that at zoom 1, a smaller one when the player zooms in.
Smoothing, light by the hour, burnt earth and slopes work on the new ground as before.
Long stays on a large map no longer fill memory with pictures of every hour.

## Authority

- Owner: «ставь в параллель». Map pictures at densities 2 and 4 start with a bound on memory.
- DIV-8011: the map may be composed at density 2 or 4 when a mod brings ground pictures.
- DIV-4876: the smooth map at a zoom is one picture scaled once onto the window.

## Rules

1. The eight map caches share 256 MiB per view and may exceed it for pictures used in the last 120 map frames.
2. Under pressure the oldest unused pictures go first. Returning to the same light rebuilds a discarded picture.
3. A missing ground tile always shows the same shared fill outside the budget.
4. When daylight changes, only spell sheets with their own palette need new colours.
5. The manifest key takes 1, 2 or 4; absent is 1; any other number is refused by the key's name.
6. At 2 and 4 a mod brings only opaque strips the install holds, at the exact size, or is refused by the file.
7. A dense strip never covers the install's path. A later strip of ordinary size hides it; a later dense one wins.
8. A map pixel of 1.5 window pixels asks density 2, of 3 density 4, up to the pack and 4096 pixels a side.
9. Ground whose pictures repeat the original's pixels looks the same as the original drawn at that density.
10. When the textures in use pass the limit, the next lower density holds until the zoom or window scale changes.
11. Without such a mod, and in the map editor, the map is drawn as before. A mod of ground alone is state-free.

## Code

| kind | its one builder | change |
|---|---|---|
| Manifest key | `pkg/mod/manifestkeys.go` ManifestKeys | One row, whose numbers the editor offers as choices. |
| Install file | `pkg/mod/files.go` installFileAt | Carries the density and reads itself again. |
| File layer | `pkg/game/modfiles.go` serve | Dense strips stand beside the served paths. |
| Dense picture | `pkg/game/modpicturestore.go` newDensePicture | One check, one store of 64 MiB, one place on the tileset. |
| Map density | `pkg/ui/mapdensity.go` mapDensity | The rule, the pressure and both shaders. |
| Composition | `pkg/ui/mapzoom.go` smoothMapPlacement | The camera's zoom is the density. |
| Map picture | `pkg/ui/mapdensity.go` drawMapPicture | Every body, object, shadow, sack and spell goes through it. |
| Map textures | `pkg/ui/maptextures.go` uploadMapTexture | Eighth cache; trim reports pressure. |

## Proof

| test | rules |
|---|---|
| `TestMapTextureBudget` | 1, 2, 3, 4, 11 |
| `TestMapIsComposedAtTheDensityOfAModsGround` | 8, 9, 10, 11 |
| `TestModGroundPicturesStandBesideTheInstalls` | 6, 7, 11 |
| `TestParseManifestRefusals`, `TestWriteManifestPreservesEveryOtherByte` | 5 |
| `TestManifestChoiceOptionsNeverWriteAnUnknownChoiceNumber` | 5 |
| `TestSmoothMapPlacementRule` | 11 |
| `TestGroundPlaceholderKeyIgnoresTint` | 3 |
| `TestShadowMaskCacheHoldsOneEntryPerFrameAcrossTwoHours` | 1 |

Release tests at the release: `TestReleaseMapViewportPaintsInstalledTerrain`,
`TestReleaseSpellPassesComposeInstalledArtAroundShadowsAndBodies`.

## Open debt

- Buildings at densities 2 and 4, then bodies, trees, sacks and shots.
- A strip of density 2 under a composition at 4 is drawn without smoothing between its own pixels.
