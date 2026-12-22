# One registry of met characters, and every mission lands its players from it

## Result

A mod mission now takes its characters from the people the party has met. A companion already in the party
plays as he stands in any link of a chain, in his own gear, while the party waits, and what he gains is his. A character
who played an earlier mission plays as he ended it; one met nowhere is built and remembered. A mission after
a win, by an automatic link or handed out in a tavern and started from the world map lands its players alike,
and a row that names no party, like the editor's new row after a win, plays the main party.

## Authority

- Owner: «в общем как я вижу вообще партию» (pipeline/OWNER-RULINGS.md, «Character registry»):
  the characters met so far are one set, each with his current state; a mission names who plays it, by default
  the current party.
- Owner rulings «One person per character key», «Route makes no difference», «After-N row default» (same file).
- DIV-4001, DIV-4002: the chain and the guest party rows now name the registry; no new DIV row.

## Rules

1. When a row names a member of the party, he plays as that member while the party waits; the win is his.
2. When a row names a character with a waiting record, he plays from it; one met nowhere is built and waits.
3. When a row is reached after a win, by an automatic link or by a tavern hand-out, it lands alike.
4. When a SAVE and LOAD fall inside the mission, the win gives the same party and records.
5. When a mod's talk joins a companion, the editor's join line, the load check and the game's join name the same place.
6. When an after-N row names no party, the main party plays it; the editor's new after-N row is the main party.
7. When a later link of a chain names a party member or a waiting record, Rules 1 and 2 hold: it reads the stash.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row reader | `pkg/mod/missions.go:416` ParseMissions | no party or guest: MainParty |
| mission landing | `modmission.go:625` guestParty, `:696` metMember, `:820` startGuestMission; `winfinish.go:243` guestNext, `originalsave.go:840` waitingRegistry over `:821` originalSourceOf (the LOAD's decode) | a met key plays from the registry; a later link reads the stash's party and records |
| registry, waiting record | `modmission.go:92` registryKey, `:156` withWaiting, `:179` over; `sessionmission.go:168` waitingRecord, `:176` takeWaiting | one record per key; the LOAD graft and the win share `over` |
| win and party carry | `winfinish.go:214` guestJoiner, `:320` guestReturn, `joincatalog.go:182` rejoinWaiting, `:198` rejoined; `campaignreturn.go:197` carryMissionHome | every member recorded; the party member takes his record back |
| companion catalog | `joincatalog.go:95` townInstall.joins, `:52` meeting, `:22` mapHandovers | editor and load check read it; old list removed |
| town and map join | `joincatalog.go:151` joinMember; `sessionmission.go:196` takeMapJoined, `mapload/start.go:944` memberActor, `mapload/handover.go:30` handedPlacements | any row takes the record |
| hand-out, world map, SAV | `frontend.go:1472` campaignGuests.party, `worldmap.go:690` worldMapMissionAction; `currentsave.go:18` ExportCurrentSave, `modmission.go:945` record | unchanged; one landing reached |
| editor landing, MCP | `mapeditormodcontrols.go:126` landing, `mapinspectionworkspace.go:78` defaultGuestRoute, `mapeditormodmakemap.go:21` guestRow, `mapeditormodfields.go:480` joinPlace; `pkg/ui/mapeditorcommandmissions.go:234` write_mission | main party default; join line from the catalog |

## Proof

| test | rules |
|---|---|
| `TestAMissionLandsItsPlayersAlikeByEveryRoute` | 1, 2, 3, 4, 7 |
| `TestARegisteredCharacterPlaysALaterMissionFromHisRecord` | 2 |
| `TestMissionStartedByNumberPlaysItsDeclaredParty`, `TestModMissionFlowWaitingPartyKeepsEveryField` | 1, 2 |
| `TestTheEditorJoinLineReadsTheGamesCompanions` | 5 |
| `TestAMissionAfterAWinWithoutAPartyPlaysTheMainParty`, `TestParseMissionsRefusalsNameFileAndLine` | 6 |
| `TestEditorNewGuestMissionShowsItsCarryLine`, `TestMakeMissionOfAnUnusedMapGuestAndReplace` | 6 |
| `TestCompanionRecordJoinsAtTheLaterTownThatGrantsHim`, `TestCompanionChainKeepsOneRecordPerCompanion` | 2, 5 |
| `TestCompanionRecordJoinsOnTheMapThatHandsHimOver`, `TestCompanionRunningLinkSaveOfOneRecordStillLoads` | 2, 4 |
| `TestReleaseModMissionJoinedCompanionPlaysAsThePartyMember` | 1, 4 |
| `TestReleaseModMissionTavernHandOutPlaysTheJoinedCompanion` | 1, 3, 4 |

Release tests at the release: `TestReleaseModMissionChainPlaysAndReturns` and the two above. Unmodded town
and mission SAVs are byte-equal to the base on en and ru; evidence in `review/story1877-registry-landing/RESULT.md`.

## Open debt

- A party member who dies in a mission played away from the party comes back as he left it.
- A companion who leaves the party keeps no registry entry.
- Records of mod characters wait until a later row names them; no town meets them.
- The second game's profile join rows meet a companion "wherever"; the editor line says so.
- Test play's default companion still reads the town grants alone (`testPlayGuest`).
