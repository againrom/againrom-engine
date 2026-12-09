# The mod window shows the world map: mission points and the road to each

## Result

The mod window has a World map page beside the campaign graph. It shows the base game's world map with a mark at
every mission's point and every town's point; a mission without a point stands in a column beside the map. A modder
drags a mark onto the map to give the mission its point, chooses a mission to see the party that walks to it and the
road the game draws after the win before it, and switches what that win shows: the road, the mission's text or
nothing. Each change is one undo step and the mod's Save writes it.

## Authority

- Owner (chat): «карту мира и линии движения в моде (как граф кампаний, можно новую вкладку) и возможность
  кастомно задавать точки»; the seat's plan accepted: «Да, так».
- DIV-6037: the passage rule, the row's `passage` and `map-point`; this page reads and writes them, no new rule.

## Rules

1. With a mod open over a campaign, the World map page shows the base's world map, a mark per mission and town point.
2. A mission with no point is listed beside the map as "no point" and has no mark on it.
3. A drop of a mission's mark writes its row's map-point at the drop; a mission with no row gets one only then.
4. A mission the install's map registry places keeps that point: its mark takes no drag.
5. The chosen mission shows its party, its passage switch and the road the game's own passage decision draws.
6. Each move and switch is one undo step; Save writes the rows, which the game's mod reader loads back.
7. The MCP surface reads and writes the same rows: page worldmap, its fields, and write_mission's two fields.

## Code

| kind | its one builder | change |
|---|---|---|
| W pages | `pkg/ui/mapeditorworkspace.go:138` modPageWords, `:205` modScopePages; host `mapinspectionworkspace.go:496` | one row each |
| world map picture, marks | `pkg/game/worldmap.go:252` loadWorldMapAssets, `:1209` open, `worldmapstate.go:298` view, `pkg/ui/worldmap.go:313` ComposeWorldMap | page asks them; canvas `pkg/ui/mapeditorworldmap.go:43` |
| mission point | `pkg/game/worldmap.go:1129` missionPoint over record; builder takes draft rows | game call sites use it |
| road origin, passage | `pkg/game/missionpassage.go:95` passageOf, `:40` passageOrigin | split from missionPassage; wins as a function |
| road | `pkg/game/worldmap.go:743` worldMapRoute through `worldMapState.startTravel` | unchanged |
| map-point form | `pkg/town/catalog.go:125` MovedTo, size `typedPointSize` | towns' x and y and the mission rows share it |
| mission row write | `pkg/game/mapeditorworldmap.go:284` setRowPlace in `campaignRow`, `changeWorkspace`; `pkg/mod/missionwrite.go:189` | write_mission reaches it (`mapeditormodplace.go:229`) |
| drag and drop | `pkg/ui/editordrag.go:54` dropAt, `mapeditormodbook.go:109`, `:136` | ground target rule |

The campaign shown is `shownFlow` (`pkg/game/campaigngraph.go:685`), split from the graph page's builder.

## Proof

| test | rules |
|---|---|
| headless MCP run on a fixture mod, scratch instrument (review notes `tmp/probe.log`) | 1, 2, 3, 5, 6, 7 |
| headless MCP run on the Russian install, read only (review notes `tmp/ru/probe.log`) | 1, 3, 4, 5, 6 |
| `TestPassageWalksEachPartyFromItsLastPoint`, `TestPassageBriefShowsTheRowsTextFirst` | 5 |
| `TestModTownsPageRefusesAHalfEmptiedMapPoint` | 3 |

Release tests at the release: none.

## Open debt

- A mission the registry places cannot be moved: the game keeps the registry point and its marker overlay.
- Town marks take no drag; the Towns page's map point fields move a town.
