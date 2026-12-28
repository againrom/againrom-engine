# Check where a mission leads each starting hero

## Result

A mod author can see which mission or town follows a win without playing the campaign.
The check explains when a missing map point sends the party home and when it only changes the briefing.
The editor and the command line report the same routes. The assistant can also check one mission.

## Authority

- Owner: «вот такое надо обработать» on a report of a missing passage and the need to check the whole chain.
- DIV-6037, DIV-6730 and DIV-6731 govern the passage, party locations and road origin.

## Rules

1. Use one line per destination. Show when a start by number skips the guest link the waiting hero chooses.
2. For a guest with a map passage or just a road origin, a missing point means a warning, a briefing and no road.
3. Give file, line and fix for broken links. Check gate and building offers before warning of unreachable missions.
4. The editor checks the open project. A read of all routes or one mission gives counts and lists details on request.

## Code

| kind | its one builder | change |
|---|---|---|
| Campaign win | `pkg/game/winfinish.go` chapterDestination | Share the screen choice after recordWin and AfterWin. |
| Town offers | `pkg/game/town.go` Available | Follow announcements and the hero's handouts from chapterFor. |
| Guest start | `pkg/game/modmission.go` directGuest | Recognize the direct start from the assigned party row. |
| Briefing | `pkg/game/missionpassage.go` passageOf | Report when a missing point replaces a road with text. |
| Scenario bank | `pkg/game/secondcampaign.go` depart | The walk supplies mod exits and reads the destination. |
| Findings | `pkg/game/missioncheck.go` missionChecks | Group equal routes and tag findings by mission number. |
| Mission address | `pkg/ui/mapeditorcommandtargets.go` readMissionAt | Select the same row for reading and checking. |

## Proof

| test | rules |
|---|---|
| `TestMissionCheckFollowsTheWaitingHero` | 1, 2, 3 |
| `TestMissionCheckAtModMissions` | 1, 4 |

Release tests at the release: `TestReleaseModMissionChainPlaysAndReturns`,
`TestReleaseModMissionAfterAWinIsTheStartingHerosMap`, `TestReleaseSecondGamePlaysTheMissionsOfAMod`,
`TestReleaseTestPlayStartsTheEditedMapAsAGuestMission`.

## Open debt

- A separate hotfix should settle automatic mod links with no point after the town has opened.
