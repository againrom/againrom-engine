# A mod brings its own whole campaign

## Result

A mod can now bring its own campaign, world map and NPC data, with its maps and texts, and play as
its own campaign rather than changing one install mission. New Game with the mod active opens
its first main mission, and winning its last mission ends the campaign. The campaign runs
inside the original frame: main missions start at 10, step by 10 and stop at 150, with one town.
A mod with a mission number outside that frame is refused when it loads, and a mod without these files plays as before.

## Authority

- Owner: owner board priority epic «мод как кампания» (MOD milestone).
- Claims REG-SCN-059, REG-SCN-062, REG-SCN-063, REG-SCN-064, REG-SCN-067 and REG-GMAP-066.
- Claims SESS-START-034, SAV-CAMPAIGN-077 and MERC-LEVEL-005.
- DIV-6702 to DIV-6705 record the owner-directed differences.

## Rules

1. A mod replaces the install's scenario, world-map and NPC registries through its files; existing loaders read them.
2. A mod campaign's main missions start at 10, step by 10 and stop at 150, with one town.
3. New Game with such a mod opens its first main mission; its LastMission ends the campaign.
4. A save in that campaign keeps the same campaign fields and loads under that mod.
5. A mission number not a multiple of 10, above 150, or a second town is refused at mod load.
6. A mod without these files behaves exactly as before.

## Code

| kind | its one builder | change |
|---|---|---|
| install registries | `pkg/mod/files.go` `InstallFileKind` | `pkg/mod/kinds.go` dataKinds row admits `scenario.reg`, `globalmap.reg` and `npc.reg`; one registry kind |
| install file check | `pkg/game/modfiles.go` `serveInstallFiles` | the campaign registries parse as the registry format; `modSource` names the serving mod and file |
| campaign frame | `pkg/game/campaign.go` `checkModCampaignFrame` | one check of the mission numbers and the world map, called from `NewModFrontEnd` and the editor fork |
| campaign loaders | `pkg/game/campaign.go` `LoadCampaign`, `table.go` `LoadNPCCatalog`, `worldmap.go` `readWorldMapCatalog` | reused, no second loader |
| campaign start and end | `pkg/game/base.go` `NewGameMission` | a mod campaign opens its first mission; `campaignsession.go` `routeAfterWin` ends it |
| campaign maps | `pkg/game/modmission.go` `installedCampaignMap` | a mod campaign answers for its own missions' maps; `setModMissions` serves them |
| one town | `pkg/game/townlayer.go` `SetModTowns` | `checkModCampaignTowns` refuses a second town at mod load |
| campaign service | `pkg/game/campaignservice.go` `campaignOf` | reused by `mapeditormanifest.go` `checkSecondGame`; no second game check |

## Proof

| test | rules |
|---|---|
| `TestAModCampaignReadsThroughTheOverlayAndEndsAtItsLastMission` | 1, 2, 3, 4, 5 |
| `TestAModCampaignOutsideTheFrameIsRefusedAtLoad` | 5 |
| `TestInstallFilesAdmitTheInstallsRegistries` | 1, 6 |

## Open debt

- The editor's Campaign graph stock still reads the install's campaign, not a mod's.
