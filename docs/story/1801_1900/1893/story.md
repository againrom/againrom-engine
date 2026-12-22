# Each party's road on the world map has its colour, and a mod mission row may set it

## Result

On the world map of both games a companion's party now walks to its mission along a road of its own colour, and
the destination cross takes that colour too, also when it plays alone. The main party's road looks exactly as
before. One companion keeps one colour in every mission and after a load. A mod's mission row can name the colour
of the road to that mission from a fixed palette, and the mod window's Missions page offers it as a choice.

## Authority

- Owner (chat): «для каждого отряда (ну или просто в миссии), мы меняем цвет линии по которой идет отряд», then
  «Делай оба сразу»: the automatic colour by party and the row field together.
- DIV-6098: the road colour rule and palette. DIV-6037: the passage and its walking party, unchanged.

## Rules

1. The main party's road, the homeward road and an installed mission's road draw the install's Ball and Cross.
2. A road walked by a party other than the main party draws in its palette colour, chosen by its keys.
3. A row's `route_color` names the colour of the road to its mission and overrides the party's.
4. The destination Cross of a coloured road, the Cross alone of a passage included, takes the road's colour.
5. `againrom -check` and the launch refuse a `route_color` outside the palette, naming mod, file and line.
6. The Missions page offers Road colour as Auto or a palette name; Save writes the row and Auto removes it.

## Code

| kind | its one builder | change |
|---|---|---|
| world map route drawing | `pkg/ui/worldmap.go:326` ComposeWorldMap, `:466` worldMapRoad, `:477` tintWorldMapPicture | road colour as data |
| world map record | `pkg/game/worldmap.go:1134` worldMapEntryBuilder.record | record carries Road |
| road colour decision | `pkg/mod/routecolor.go:70` Mission.RoadColor, `:55` CompanionRouteColor, `:22` RouteColors | new |
| mission row reader, writer | `pkg/mod/missions.go:459` ParseMissions (`:574`), `missionwrite.go:17` missionPairs | one pair |
| Missions page fields | `pkg/game/mapeditormodfields.go:20` modFields, `mapinspectionworkspace.go:696` editPackageField | one field |
| mission row from the page | `pkg/game/mapeditormod.go:186` selected, `mapinspectionworkspace.go` mission, `mapeditormodhistory.go` modPackageSpec | RouteColor |

No SAV field: the colour is derived from the row and its party at each paint. Travel, passage and timing unchanged.

## Proof

| test | rules |
|---|---|
| `TestPassageWalksEachPartyFromItsLastPoint` | 1, 2, 3, 4 |
| `TestWorldMapCompositionStampsBallOnlyAtEveryEighthRevealedCoordinate` | 1, 4 |
| `TestEditorMissionFormWritesTheRoadColour` | 5, 6 |
| `TestMissingOrMalformedModIsRefusedByName` | 5 |

Release tests at the release: none.

## Open debt

- The MCP row table (`write_mission`) does not read or write `route_color`; the Missions page does.
