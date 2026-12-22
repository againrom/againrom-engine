# Each character carries a world-map place, and a companion party's roads start from it

## Result

In a mod campaign of the first game, the hero and every companion now remember where they stand on the world map.
A companion party walks to its next mission from the places its members reached: its own last win, or the town
where a companion joined, and a companion in the main party follows the main party's wins. When the members stand
at different places, one road is drawn from each place to the mission at the same time. A map maker can force the
road's start with a mission row field. The base campaign draws its roads and writes its saves as before.

## Authority

- Owner direction (chat on unsealing_mystery), BACKLOG "Character world-map location and party roads".
- DIV-6730 and DIV-6731 state the new places and the row field.
- DIV-6037: the passage rule, now reading the places; DIV-5738: the main party's road, unchanged.

## Rules

1. A new campaign has no place for anyone, so a companion party's first mission shows the destination cross alone.
2. When a party wins mission n with a world-map point, every member who played it stands at n, main party too.
3. When a companion joins (town grant, tavern talk, any join), it stands at the town it joined in.
4. A leave changes no place, and a win of a mission without a world-map point changes no place.
5. A mission row's `road-from` forces that mission's road to start at the named mission, one road.
6. A companion party walks from the distinct places of its members that have a point; none gives the cross alone.
7. Several distinct places draw several roads to the mission at once; the party flag starts at the first.
8. A mod save that holds places is a SAVX save and reads them back; an older mod save derives them from its wins.
9. The main party's road and the base campaign's saves are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| road origin | `passageOrigin` (`pkg/game/missionpassage.go`) | origins from places and `road-from`; the won-mission search removed |
| character place | `characterLocations.set` (`pkg/game/charlocation.go`) | new state on the town and snapshot |
| town carrier | the carrier table (`pkg/game/worldcarriers.go`) | one row: win sets, capture and restores copy |
| join | `joinMember` (`pkg/game/joincatalog.go`) | sets the join town |
| mod mark record | `markDocumentForMods` / `applyModMark` (`pkg/game/modmark.go`) | `locations` record, SAVX, `deriveLocations` |
| place point | `worldMapEntryBuilder.placePoint` (`pkg/game/worldmap.go`) | a mission or a town's point |
| road drawing | `startTravel` (`pkg/game/worldmapstate.go`), the stamp helper (`pkg/ui/worldmap.go`) | extra roads |
| mission row field | the row parser and writer (`pkg/mod/missions.go`, `missionwrite.go`) | `road-from` |

## Proof

| test | rules |
|---|---|
| `TestCharacterLocationsDriveTheRoads` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestPassageCompanionWalksFromItsLastWonPointAcrossATown`, `TestPassageWalksEachPartyFromItsLastPoint` | 6, 9 |

Release tests at the release: none named; the world-map release witnesses run at the release.

## Open debt

- The map editor's road preview draws the first origin only and has no `road-from` field yet; none filed.
