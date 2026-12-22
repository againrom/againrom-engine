# The party that plays a mission walks to it from its own last point

## Result

After a win that opens a mod's next mission with no town between, the first game now always shows a passage. The
road is walked by the party that plays the next mission, from the last mission with a point that party won on the
way. A mission without a point does not move the party: it shows its title and world-map text with a continue
button. When the main party takes over again after other missions, it walks on from the last point it won.

A mod row can give a mission a point on the world map and choose the road, the text or no screen. A town SAVE is
refused while a passage leads into a guest link the win began.

## Authority

- Owner (chat): «Не хочу костылей»; the accepted rule «Да, так»: the walker is the mission's `party`, its origin the
  last mission that party won, links of one chain one journey, `passage = "map" | "brief" | "none"`.
- DIV-6037: the passage rule and its defaults. DIV-5738: the installed campaign's road, kept.

## Rules

1. The passage into a mission is walked by its row's party from the last mission with a point that party won.
2. A mission without a point, its own text screen included, does not move the party.
3. A link another party plays after another such link walks from the link before; a save inside it keeps that.
4. The text screen shows the row's title and briefing, else its texts folder's files, else the default.
5. The installed campaign's win of 10 walks the base's road to 20.

## Code

| kind | its one builder | change |
|---|---|---|
| passage decision | `pkg/game/missionpassage.go:87` missionPassage, `:40` passageOrigin | new; data of the rows |
| world-map travel | `pkg/game/worldmap.go:529` beginWorldMapTravel; `secondworldmap.go:161` missionEntry, page's openWorldMap | origin from the passage |
| win routes | `pkg/game/winfinish.go:77` winRowSets, `:349` chapterRoute, `:367` chapterTravel | route defers to travel |
| map record, map-point | `pkg/game/worldmap.go:1124` record, `:397` townMapPoint (towns' resolver) | row point when unplaced |
| mission text panel | `pkg/game/worldmap.go:365` missionText, `worldmapstate.go:298` view, `secondworldmap.go:322` | row text first, one card |
| row reader, writer | `pkg/mod/missions.go:451` ParseMissions, `towns.go:681` townMapPoint, `missionwrite.go:17` | two pairs |
| SAVE admission | `pkg/game/resume.go:83` Snapshot, `saverefusal.go` first and second tables | refusedPassage row |
| MCP row table | `pkg/game/mapeditormodplace.go:17` ModMissionPlaces, `pkg/ui/mapeditorcommandwindow.go:640` | two fields |

No SAV field: the origin is derived from the won missions, the rows' parties and the automatic links.

## Proof

| test | rules |
|---|---|
| `TestPassageWalksEachPartyFromItsLastPoint` | 1, 2, 3, 5 |
| `TestPassageBriefShowsTheRowsTextFirst` | 4 |

Release tests at the release, EN and RU: `TestReleaseOwnerMissionTwentyEndSAVTravelsToMissionTwenty` and
`TestReleaseLoadedZeroAutoGetMissionTravelsToMissionTen` (the installed road);
`TestReleaseModMissionChainPlaysAndReturns`, `TestReleaseEditorPublishedModChainSAV` and
`TestReleaseGuestPartyMemberWieldsAnAddedWeaponRow` (a chain link's text).

## Open debt

- The homeward road after a link another party played still starts at that mission's point, not the main party's.
- The mod window's World map page (next story).
