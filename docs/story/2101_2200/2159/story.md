# Long visits to large maps use less memory

## Result

Players can stay on a large map through changes of daylight without keeping every picture from every hour.
The game keeps pictures in frequent use. When the player returns to a place after a long absence,
the game can build its pictures again from the same artwork and light.

## Authority

- Owner: «ставь в параллель». Map pictures at densities 2 and 4 start with a bound on memory.

## Rules

1. The seven map caches share 256 MiB per view and may exceed it for pictures used in the last 120 map frames.
2. Under pressure the oldest unused pictures go first. Returning to the same light rebuilds a discarded picture.
3. A missing ground tile always shows the same shared fill outside the budget.
4. When daylight changes, only spell sheets with their own palette need new colours.

## Code

| kind | its one builder | change |
|---|---|---|
| Map textures | `pkg/ui/maptextures.go` uploadMapTexture | Count four bytes per pixel and track use across ground, sprites, stone, tints, outlines, shadows and effects. |
| Map frame | `pkg/ui/mapzoom.go` drawMap | Advance the frame before any layer draws. |
| Ground fill | `pkg/ui/viewer.go` placeholderImage | Return the fill directly for absent slots. |
| Spell pictures | `pkg/ui/spellbolt.go` effectImage | Release stale palette entries through the shared budget. |

## Proof

| test | rules |
|---|---|
| `TestMapTextureBudget` | 1, 2, 3, 4 |
| `TestGroundPlaceholderKeyIgnoresTint` | 3 |
| `TestWindowUnshadedToggleReturnsTheLitPixelsAndTheLitTexture` | 2 |
| `TestShadowMaskCacheHoldsOneEntryPerFrameAcrossTwoHours` | 1 |

Release tests at the release: `TestReleaseMapViewportPaintsInstalledTerrain`,
`TestReleaseSpellPassesComposeInstalledArtAroundShadowsAndBodies`.

## Open debt

- Map pictures at densities 2 and 4 for ground and buildings.
- Map pictures at densities 2 and 4 for bodies, trees, sacks and shots after ground and buildings.
