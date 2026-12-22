# A save records where the party stands on the world map, and a loaded marker shows its own picture

## Result

A save made in town now records whether the party stands on its town's point of the world map, as the original does,
so a save taken while the party is out on the map no longer claims it is at home. Loading a save puts the party on
the town's point or on the chosen mission's point by that record, as the original does. A map marker loaded from a
save shows the picture the save names, also for a mission the map's own list gives no picture, and saving again
writes every loaded marker back unchanged.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «SAV rows the EXP-0677 field map answers», item 4.
- `SAV-1331`, `SAV-CAMPPOS-072`: SAVE writes `+0x120` = 1 only on MapPoint 0; LOAD places nonzero on MapPoint 0,
  0 on the selected mission's object; entry on MapPoint 0 runs the latched-mission arm, elsewhere skips it.
- `SAV-1329`: the -1 mission end completes and walks to MapPoint 0; owner directions 1088 and 1091 and DIV-3799,
  DIV-3800 keep the other arms.
- `SAV-1473`, `TAVERN-024`, `SAV-CAMPMARK-073`, `TOWN-123`: a marker entry is mission, path, picture from the path,
  two trailing words; the reader reads all, the writer writes all but the picture.
- DIV-137 narrowed and typed DEVIATION (entry with a restored away point walks home); DIV-418 narrowed.

## Rules

1. A town SAVE writes the first-MapPoint word 1 when the party stands on its town's point, else 0.
2. A party that has not travelled since the game began or loaded keeps its record's word.
3. LOAD of any nonzero word places the party on the town's point, where the scrolls of announced missions show.
4. LOAD of 0 places the party on the selected mission's map object, where no scroll shows.
5. A restored marker entry paints the picture its own path names, whatever the registry row says.
6. A SAVE writes every restored marker entry back with its mission, path and two trailing words.
7. A newly selected marker is written with its registry path and two zero words.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign SAV writer | `pkg/game/campaignrecord.go` campaignRecord, routes `campaignRecordRouteOf` | town routes take `homePosition`: the word from the snapshot's `WorldMapHome`, else campaignTail |
| snapshot capture | `pkg/game/resume.go` Snapshot | `save.go` snapshotWorldPosition records whether the party stands on its town's point |
| SAV campaign reader | `pkg/formats/sav/campaign_tail.go` projectCityCampaign | unchanged: any nonzero word reads as set |
| world-map entry path | `pkg/game/secondworldmap.go` openWorldMap | `worldmap.go` restoredWorldPosition through `campaigntail.go` relationPoint |
| world-map marker builder | `pkg/game/worldmap.go` markWorldSelected, addWorldMarker, worldMapAssets.marker | restored entries enter by their own path; the picture is keyed by name (worldMarkerPicture) |

## Proof

| test | rules |
|---|---|
| `TestTownSaveWritesTheFirstMapPointWordFromThePartysPosition` | 1, 2 |
| `TestLoadPlacesThePartyByTheFirstMapPointWord` | 1, 3, 4 |
| `TestRestoredMarkerEntriesPaintTheirOwnPictureAndSaveTheirFields` | 5, 6 |
| `TestWorldMapMarkerMissionsKeepsRestoredEntriesThatNameAPicture` | 5 |
| `TestSelectionAfterZeroMarkerImportRoundTripsToTheProductionWorldMap` | 7 |
| `TestRestoredMapPointAndImportedMarkerReachTheProductionWorldMap` | 3, 4, 5 |

Release tests at the release: `TestReleaseKargallasWorldMapObjectBuildsNoMarker` (call site changed),
`TestReleaseCitySaveProjectsCurrentMapPoint`, `TestReleaseLoadedTownWritesItsTailBack`,
`TestReleaseTownSAVMarkersKeepAppendOrder`, `TestReleaseCitySAVKeepsAMarkerSelectedAfterTheLoad`,
`TestReleaseWorldMapMarkerHistorySurvivesNativeSaveLoad`, `TestReleaseVictoryAppReturnsHomeAndBlocksPendingSave`,
EN and RU.

## Open debt

- DIV-137: the route the at-home entry builds, `R1670`'s effect, and entry with a restored away point.
- DIV-418: where paint draws an entry and what an unloadable path draws.
