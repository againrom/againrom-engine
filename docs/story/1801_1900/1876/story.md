# A mod mission after a win lands the main party too

## Result

A mod mission played after a campaign win can now land the main hero's current party. The party enters it as
the win left it, with its purse, and plays it. After the win it goes on with what it gained, lost or picked up:
to the town that win opens, which grants its companions as without the mod, or to the next mission of the chain.
A save inside that mission or after it keeps that state. The map editor's Missions page and its tools offer and
show the main party for such a mission; a companion landing plays as before.

## Authority

- Owner: «можно выбрать текущий отряд главного героя (по дефолту) ... можно выбрать отдельного персонажа»
  (pipeline/OWNER-RULINGS.md, Companion missions).
- Owner, on the open debt of story 1873: «Как рекомендуешь», then «Запускай все в параллель».

## Rules

1. When a row after a win names the main party, the mod loads and that win opens it with the party as it stands.
2. When it opens, the party and the town's purse enter it; no party waits in a SAV.
3. When it is won, the campaign carry brings the party home and the town of the earlier win opens and grants.
4. When it is saved inside and loaded, or saved in the town after it and loaded, the party's gains stay.
5. When a chain mixes the landings, each link plays its own and the town gets both the party and the record.
6. When the editor or its tools set the main party on such a row, the page and the read show it and the mod loads.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row reader | `pkg/mod/missions.go:420` ParseMissions | `party = "main"` on a row after a win |
| mission landing | `pkg/game/modmission.go:568` guestParty, `:749` startGuestMission | main party as data: no stash |
| link record | `pkg/game/sessionmission.go:202` playing, `:208` main, `:235` guestEntry | the campaign door opens it |
| win of a link | `pkg/game/winfinish.go:242` guestNext, `:274` guestHome, `:311` guestReturn | main link goes on in the session |
| party carry | `pkg/game/campaignreturn.go:197` carryMissionHome through carryWin | unchanged, reused |
| town arrival | `pkg/game/campaignsession.go:276` enterTown | recordWin's tail, shared |
| SAV producer | `pkg/game/currentsave.go:18` ExportCurrentSave; `modmission.go:874` record, `:899` restoreGuest | stashless record |
| editor landing | `mapeditormodfields.go:81`, `:314` missionLanding; `mapeditormodcontrols.go:126` | main party on every row |

No second landing path, carry or SAV producer was added.

## Proof

| test | rules |
|---|---|
| `TestMissionAfterAWinTakesTheMainParty` | 1 |
| `TestModMissionAfterAWinPlaysTheMainParty` | 1, 2, 3, 4 |
| `TestModMissionChainMixesMainPartyAndCompanionLinks` | 3, 5 |
| `TestCompanionRecordJoinsAtTheLaterTownThatGrantsHim`, `TestModMissionFlowWaitingPartyKeepsEveryField` | 5 |
| `TestEditorAfterAWinRowOffersAndShowsTheMainParty`, `TestWriteMissionSetsTheMainPartyAfterAWin` | 6 |

Release tests at the release, on the EN and RU installs: `TestReleaseModMissionMainPartyAfterAWinCarriesItsState`.

## Open debt

- A new row after a win still defaults to a companion in the editor; the main party is chosen (owner question).
- A main-party link after a companion link plays with the companion joined if the chain's town grants him.
