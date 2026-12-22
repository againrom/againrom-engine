# A mod hero body supplied as the original's own sheets

## Result

A mod can now give a weapon its own hero picture as sheets in the original's format, one per armour look, with
the outline sheet beside each. Such a hero wears the player colour and the outline as a shipped hero does, and
falls with its own dying frames when the mod gives them. PNG hero pictures keep working as before and keep their
own colours. The mod check now names a PNG hero sheet whose half-transparent pixels or extra colours are lost.

## Authority

- Owner: a mod must be able to replace a hero's picture per weapon row with sheets in the original's own format.
- Owner defect: with a PNG body for Pick Hammer the hero's hands show a player colour.
- `HERO-APPEAR-042`, `HERO-APPEAR-046`, `HERO-APPEAR-053`: a hero is one body sheet per directory, chosen by name.
- `DIV-2913`, `DIV-2914` updated in place: what a supplied body carries; DIV-2913's dying-block revisit is met.

## Rules

1. When a body names `.256` sheets, each directory's sheet and its `spritesb.256` outline are drawn, owner shaded.
2. A `.256` body takes geometry and animation from `class` keys; engine keys, or no size or phases, are refused.
3. Only a `.256` body whose keys give dying phases is its own corpse; every other body falls as the dying body.
4. `heroes` and `heroes_l` are both PNG or both `.256`; PNG grid keys are refused on a `.256` body and vice versa.
5. A sheet with fewer frames than its keys address, or one the decoder refuses, is refused naming file and line.
6. A PNG body draws its own colours exactly and is never owner shaded.
7. The check warns once per PNG file holding alpha 1 to 254 pixels or more than 256 colours, naming the file.
8. A shipped body name stays refused; shield forms and weapon mappings work for `.256` bodies as for PNG ones.

## Code

| kind | its one builder | change |
|---|---|---|
| hero body sheet | `modBodyClass` (`pkg/game/modbodies.go`), `LoadHeroBody` (`pkg/game/heroart.go`) | `.256` form as data; own corpse kept |
| unit sheet decode | `sheetCache.frames`, `boundaryFrames` over `pkg/formats/spr256` | reused through `memorySource` |
| class keys parser | `parseClassKeys` (`pkg/mod/creatures.go`) | moved out of `ParseCreatures`; used by `ParseBodies` |
| class keys apply | `applyClassKeys` (`pkg/game/modcreatures.go`) | moved out of `buildModCreature`; used by bodies |
| class keys writer | `classValue` (`pkg/mod/creatures.go`) | used by `creatureSourceRows` and `bodySourceRows` |
| file beside a sheet | `mod.ReadBeside` (`pkg/mod/creatures.go`) | moved out of `ReadCreatures`; reads a body's outline |
| mod data warnings | `SetModData` report (`pkg/game/moddata.go`) | body sheet warnings joined |
| PNG cell palette | `cutBodySheet`, `bodyPalette` (`pkg/game/modbodies.go`) | answer alpha and colour facts |

## Proof

| test | rules |
|---|---|
| `TestModBodyFrom256SheetsDrawsShadedWithOutline` | 1, 2, 3, 8 |
| `TestModPNGBodyDrawsItsOwnColoursAndWarnsLossyPixels` | 6, 7 |
| `TestModBodiesMapWeaponsAndBuildASuppliedBody` | 3, 6, 8 |
| `TestModBodiesRefusalsNameModFileAndLine` | 2, 5, 8 |
| `TestParseBodiesRefusalsNameFileAndLine` | 4 |

Release tests at the release: `TestReleaseModBody*` in `pkg/game/modbodies_release_test.go`.

## Open debt

- The map editor Bodies page authors PNG bodies only; a `.256` body shows without a sheet check. None filed.
