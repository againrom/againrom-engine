# The other game's creatures list in the Units palette and become the mod's own on placement

## Result

A first-game mod with the second-game folder set lists the second game's Units rows in the Units palette, in
the group "Other game's creatures", each with the picture its class draws. Placing one writes a row of the new
creatures file and copies the creature's sheet, outline sheet, colour table, portrait and sounds into the mod's
assets; a second placement reuses the row. The mod then plays the creature, saves and loads it,
and keeps it with the second game's folder gone. The creature plays by the first game's unit rules.

## Authority

- Owner: «adding monsters from RoM2 could also be added as a feature for mod editor — structures and building
  already can be imported».

## Rules

1. A first-game mod with the second game's folder lists that game's creatures in one Units group with pictures.
2. Placing one writes one row marked `second-game:<row>` with frames, colours, portrait and sounds; the next reuses it.
3. The saved mod lists, draws, sounds and plays the creature without the second game.
4. The placed creature acts in a mission tick and keeps its class, place and health over SAVE and LOAD.

## Code

| kind | its one builder | change |
|---|---|---|
| other-game import route | `otherGameArt` (`pkg/game/mapeditormodspellpictures.go:199`), `resolveOtherCreature` (`pkg/game/mapeditormodcreatures.go:333`) | the art loads the other game's units, sounds and Units table; the creature row resolves as the structure row does |
| mod creature rows | `modClassKind` (`pkg/game/modstructures.go:24`), its row `creatureClassKind` (`pkg/game/modcreatures.go:38`) | a third class kind: class, Units row, sounds and flight geometry under one id |
| mod data kind | `dataKinds` row `creatures` (`pkg/mod/kinds.go:464`) | parse, merge, read and write of `data/creatures.toml` |
| unit class loader | `unitSet` (`pkg/game/units.go:91`) | draws the mod sheet from its bytes |
| picture import | `modAssets` (`pkg/game/modassetimport.go:43`) | `creatures` rows for `.256`, `.pal`, `.bmp`, `.wav` |
| sound import | `SoundBank.withSlots` (`pkg/game/sound.go:132`) | the mod's WAVs answer slots above the archive's |
| Units palette | `NewRecordStep` "identity" with `otherCreatureGroup` (`pkg/game/mapeditormodcreatures.go:389`) | the other game's group; a written row leaves the other groups |

No second builder was added; no archtest ceiling moved.

## Proof

| test | rules |
|---|---|
| `TestPlacingAnOtherGamesCreatureWritesItsModRowAndTheModKeepsItWithoutThatGame` | 1, 2, 3 |
| `TestAnOtherGamesCreatureOfAModPlaysAndSurvivesSaveAndLoad` | 4 |

Both read the installs: `gameversions/ru` with `rom2-ru`, then `en` with `rom2-en`. Release tests at the release: none.

## Open debt

- The second game's Units columns past this game's width and its server id are dropped; its own unit rules do not play.
- A second-game skeleton's corpse class becomes the creature itself.
- A projectile id names this game's projectile of that number.
- A second-game mod lists no first-game creatures: its map places a creature by server id, so the row needs a
  server id column and the second game's Units width.
