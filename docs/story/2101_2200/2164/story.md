# A mod moves the world-map point of any mission

## Result

A map maker can now move any mission on the world map, the game's own missions too, in both games.
The World map page of the editor drags the mission to its new place, and one button brings the game's place back.
The roads, the cross, the mark of a won mission and the party that stands there follow the mission.
Other missions that stood on the same place stay where they were.
A saved game opens without such a mod, and the party then stands at the game's own place.

## Authority

- Owner: on the world map the point may be moved for the game's own maps too, not only for a mod's.
- Owner: it is done in a mod, through the World map page.
- DIV-8043: a map point of a mod wins over the place the game gives a mission.
- DIV-6667 and DIV-6037: the roads between places follow the present rules.

## Rules

1. A `[[mission-point]]` table of `data/missions.toml` holds `number` and `map-point`, both required.
2. A file gives one mission one point: a second table, or a table beside a row with a point, is refused at its line.
3. The point of a mod, from a table or a row, wins over the registry of the first game and the catalogue of the second.
4. The last mod in load order gives the point, with or without `load-after`, and every point it takes over is listed.
5. A table for a mission nobody has, or for a place the map has not, moves nothing, and the check warns of it.
6. In the second game a point by object is refused. A point by record is good for a mission the map already lists.
7. A moved mission leaves the others of its map object with the object, its text and its mark.
8. The mark of a moved mission shifts by as much as the mission. A small picture is centred on it.
9. The roads to and from the mission, its cross and the way home use the moved point.
10. A SAVE writes the registry's object number and the position word against the moved point.
11. A first-game LOAD stands the party at the moved point, or at the game's own once the mod is off.
12. A mod that holds only such tables is not needed by a save.
13. The page writes the point into the row that adds the mission or states a point already, else into a table.
14. Clear takes the mod's point away, and its label says when the game's place comes back.
15. The page names the other mods that move the chosen mission.
16. Missions on one place are all in the list, and the tip of each mark names the others.
17. A save of the page keeps the other tables and the comments of the file.
18. The page opens for the second game with the choice, the map, clear and the road, also of an ordinary departure.
19. Towns stay fixed on this page.

## Code

| kind | its one builder | change |
|---|---|---|
| place on the world map | `pkg/game/worldmap.go` worldMapEntryBuilder | Asks the mods' point before the registry and the catalogue |
| reader of the missions file | `pkg/mod/missions.go` ParseMissions | One more table |
| writer of rows | `pkg/mod/missionwrite.go` writeRowFile | Point tables are rows of the same writer |
| merge of mods | `pkg/mod/layer.go` Merge | One more pass, ordered by loading |
| state of a mod in a save | `pkg/mod/kinds.go` dataKinds | The missions kind says when it changes none |
| World map page | `pkg/game/mapeditorworldmap.go` worldMapFields | Any mission moves; the second game is served |

## Proof

| test | rules |
|---|---|
| `TestParseMissionsRefusalsNameFileAndLine` | 1, 2 |
| `TestTheLastModInLoadOrderMovesAMission` | 3, 4, 12 |
| `TestSecondCampaignTakesTheExitsOfMods` | 5, 6 |
| `TestWorldMapPageMovesAMissionOfTheGame` | 3, 7, 8, 9, 10, 11, 13, 14, 15, 16, 18, 19 |
| `TestMissionAtFirstMapPointComparesPoints` | 10 |
| `TestMissionWriterKeepsSourceAndChangesOnlyTheSelectedValue` | 17 |
| `TestWorldMapPageClickPlacesTheChosenMission` | 13, 14 |

Release tests at the release: none.

## Open debt

- none
