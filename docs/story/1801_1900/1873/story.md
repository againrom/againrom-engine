# A companion mission keeps the chosen hero and hands the companion's record to the place that meets him

## Result

A mod mission lands the main hero's current party, the default, or one companion of the campaign; each
mission of a chain lands its own. The main party plays as the install's mission. With a companion the hero
the player chose stays the main hero; every hero role and speaker resolves against him. After the win the
companion's record waits in the save. The first later town that grants him, or map that hands him over,
takes that record, with what he gained and carried, instead of the installed one.

Two companions of one chain wait side by side, each taken by him only.

## Authority

- Owner: «1) можно выбрать текущий отряд главного героя (по дефолту) 2) можно выбрать отдельного персонажа,
  который может быть компаньоном ... мы встретим Бриана, и он там будет именно из нашей игры»
  (pipeline/OWNER-RULINGS.md, Companion missions).
- Owner: «ГГ то тот который выбран ... и мы сейчас играем Магом-предателем» (same file: Guest mission hero
  roles, Guest mission «Me» speaker, Guest mission triggers).
- HERO-JOIN-120, HERO-JOIN-126: the shipped companions come from town AddHero and from map instants 19 and 22.

## Rules

1. When a mission lands one companion, the chosen main hero resolves every hero role and composed record.
2. When a companion mission is won, his record waits and the first later town that grants him takes it.
3. When a later map hands him to the player, the map builds him from the record, and its win ends the record.
4. When the waiting record is saved and loaded, before or on that map, it still waits.
5. When the campaign meets him nowhere after the mission, the load says so and the mission still plays.
6. A guest row with a chapter, and a party row of one installed character, land that companion; no file is rewritten.
7. When the links of a chain land two companions, in either form, the mod loads and saves, and both records wait.
8. When a later link lands the same companion, his later record replaces the earlier.
9. The editor's landing offers the main party or one companion, from every companion of the campaign, 21 to 24 by role.

## Code

| kind | its one builder | change |
|---|---|---|
| hero band, composed rows | `guestMission.leavesHeroOut`, `mapload.tableForPartyNPCs` | guest form counts; GuestHero composes |
| mission row | `pkg/mod/missions.go` ParseMissions, `missionwrite.go` | chapter optional; `Mission.Companion` |
| waiting record | `guestMission` chain: `withWaiting`, `waiting`, `joining`; `Town.takeGuestJoining` | one record per companion; one list for town and map |
| town join | `CampaignSession.joinMember` | any later chapter that grants him |
| map join | `mapload.memberActor` (the party's minting), `handedPlacements`, `Table.Waiting`; `Town.takeMapJoined` | placement minted from the record; win ends it |
| companion list | `campaignCompanions` in `joincatalog.go`, `mapload.MapHandovers` | towns and map handovers as data |
| NPC choice labels | `MapInspector.npcChoices` | callers pass the row's hero roles |
| editor landing, join line | `missionLanding`, `editModControl` landing, `joinPlace` | main party or one companion; read-only line |

## Proof

| test | rules |
|---|---|
| `TestCompanionMissionKeepsTheChosenMainHero`, `TestAGuestPartyComposesTheNPCsForTheChosenHero` | 1 |
| `TestCompanionRecordJoinsAtTheLaterTownThatGrantsHim` | 2, 4, 6 |
| `TestCompanionRecordJoinsOnTheMapThatHandsHimOver` | 3, 4 |
| `TestModMissionFlowWarnsPastGuestTown` | 5, 6 |
| `TestModMissionFlowWaitingPartyKeepsEveryField` | 6 |
| `TestCompanionChainKeepsOneRecordPerCompanion` | 4, 7 |
| `TestCompanionChainReplacesARecordAndAMapTakesOnlyItsCompanion` | 3, 8 |
| `TestCompanionRunningLinkSaveOfOneRecordStillLoads` | 4 |
| `TestCompanionChoicesHoldTheCampaignsCompanionsByRole` | 9 |
| `TestEditorNewGuestMissionShowsItsCarryLine`, `TestEditorMissionPageEditsClassAndSexAndShowsCarryAndOff` | 5, 9 |

Release tests at the release, on the EN and RU installs: `TestReleaseModMissionGuestPlaysAndJoins`,
`TestReleaseModMissionGuestWaitsForAHeldGrant` (named, not run in the lane).

## Open debt

- No release witness yet plays a companion mission before map 40 and checks Brian joins from the record (EN, RU).
- A guest-kind row (after a mission) lands one companion only; a main party there has no run time (owner question).
