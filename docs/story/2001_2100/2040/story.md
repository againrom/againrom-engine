# Side missions 1 to 9 in a mod campaign

## Result

A mod campaign may hold side missions numbered 1 to 9, before the first main mission 10.
The first town the player reaches offers them through its ordinary offer path.
They never open the town early, so a save inside mission 10 loads with the town closed.

## Authority

- Maintainer direction: side missions 1 to 9 in a mod campaign. An engine-only extension.
- The original's handling of mission numbers below 10 is not known; none is claimed and no
  divergence row is written.

## Rules

1. The campaign frame accepts side numbers 1 to 9 in a mod's scenario.reg and globalmap.reg.
2. Side 11 to 19, missions above 150 and a first main other than 10 stay refused.
3. A side mission 1 to 9 never sets the town boundary or moves the town reward.
4. A side mission 1 to 9 in any chapter's lists is offered in the first town until won.
5. A mission 1 to 9 added through data/missions.toml passes validation.

## Code

| kind | its one builder | change |
|---|---|---|
| Campaign frame | `checkModCampaignFrame` | Accept 1 to 9 through `isChapterZeroSide`. |
| Town boundary | `TownBegins` | Skip side numbers 1 to 9. |
| Offer lists | the registry read | `settleChapterZeroSides` moves 1 to 9 to the first town chapter. |
| Mission flow numbering | `pkg/mod/missionflow.go` | No change; 1 to 9 already passed. |

## Proof

| test | rules |
|---|---|
| `TestAModCampaignSideMissionBelowTenLoadsAndIsOfferedInTheFirstTown` | 1, 2, 3, 4, 5 |

The test wins missions 10 and 20 with `FinishMissionWithRoster`, reaches the town of chapter 30,
takes side mission 5 from its tavern and records its win as a side win.

## Open debt

- A campaign with no town keeps its lists; no test covers it.
- No test reloads a save written inside a side mission 1 to 9. The one SAV producer writes the
  mission field as any positive number.
