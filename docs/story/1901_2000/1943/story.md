# A mod inserts missions into the campaign chain, and they start as the install's mission 20 starts

## Result

A mod already puts its own missions between two campaign missions with campaign rows and their successor
links: the win of 10 plays the mod's 11, then 12, then the install's 20, and without the mod 10 leads to 20.
Such a mission now starts as the install's 20 starts after 10: the walk on the world map when both ends have
a point, else the mission opens at once, with no text screen and no continue button unless its row asks for
one. The editor's mission tools place a map into the chain after a chosen mission, and saving writes the rows.

## Authority

- Owner: «надо делать, это важный функционал для вставки доп миссий».
- Owner: an inserted mission's mercenaries and rewards are those of the main mission before it.
- Owner: «задания ... которые идут через autogetmission должны при запуске показываться как запуск карты миссии,
  (как миссия 20 например)»; DIV-6037 states it.
- REG-SCN-063: a mission section's own successor key routes its win; 10 declares 20.

## Rules

1. When a mod's campaign rows link 10 to 11, 11 to 12 and 12 to 20, the win of 10 plays 11, 12, then 20.
2. When the mod is off, the win of 10 leads to 20 again.
3. While an inserted mission plays, the campaign stands on the main mission before it; it pays only its own payment.
4. When a row an automatic link reaches has no passage and no road, its mission opens at once, as 20 does.
5. When that row names a passage, the passage it names plays.
6. When place_mission names kind campaign and after N, the map or mission goes into the chain after N.
7. When move_mission places a draft map after N, it goes into the chain after N as rule 6 places it.
8. When the editor saves an inserted mission, the mod's missions file holds the campaign rows and links of rule 1.
9. When place_mission names kind guest after a mission that leads to another mission, it is refused as before.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign route | `pkg/game/campaign.go` withModMissions | none; proved as it stands |
| passage into a mission | `pkg/game/missionpassage.go` passageOf | an automatic link's row defaults as an installed mission |
| editor mission placement | `pkg/game/mapeditorgraphplace.go` placeMission | place_mission and move_mission reach it |
| editor command arguments | `pkg/ui/mapeditorcommandwindow.go` decodePlaceMission | kind campaign takes after |

## Proof

| test | rules |
|---|---|
| `TestModCampaignRowsInsertMissionsIntoTheChain` | 1, 2, 3, 4, 5 |
| `TestPassageWalksEachPartyFromItsLastPoint` | 4, 5 |
| `TestEditorToolsInsertMissionsIntoTheChain` | 6, 7, 8, 9 |

Release tests at the release: `TestReleaseEditorPublishedModChainSAV`,
`TestReleaseMissionTenWinSAVRoutesMissionTwentyHome`.

## Open debt

- A typed number that a link leads into must be above the main mission the campaign stands on: the mod
  reader refuses a lower one. The number the editor offers lies between the mission and its successor.
- Switching off an inserted mission while the row before it still links to it refuses the mod.
