# Inn offers only what the original would, hunts count every kill of their kind, and reward cells read as the original

## Result

On a second-game session map an Inn now offers a quest only when the original would: a target must be of a class
the Inn admits, close enough and near the hero's strength, a summons needs a mage who knows its spell, and a rival
must own an Inn. A hunt names a kind of creature by class and level. Every kill of that kind by the quest's player
counts, of a creature the map placed or of a group member that returns in its place, so a hunt can ask for more
than the map holds at first. A creature that arrived any other way has no level and never counts.

The session Inn's reward page shows the coin picture on the gold cell, the XP label on the experience cell, the
Upgrade magic label after them and Selected on the chosen cell. Town Inns, campaign and single-player map Inns keep
their reward rows; the first game is unchanged.

## Authority

- Owner: «Да, отдельной историей», «Прочитать оригинал», «Прочитайте оригинал».
- Owner, on the hunt: a respawning group makes a larger count reachable; build it as the original, N not capped.
- R2-ENGINE-3900: block 1's key, count, value and the hunt's kill count; N is not bounded by the count.
- R2-ENGINE-3901, 3902: the level, distance and structure helpers and every block's conditions, RU and EN.
- R2-ENGINE-3903, 3904: the reward cells' picture, rows and points; rows from main text.
- DIV-5310 and DIV-6231 keep the Medium readings and the unread terms.

## Rules

1. When a session Inn builds offers, each block tests the class gate, level window and distance its claim reads.
2. When the install is Russian, a group-kill offer skips the Inn owner's groups; the English install offers them.
3. When the hero is no mage or lacks spell 22, no summons is offered; a rival needs flag +0xa60 and an Inn.
4. When a hunt is offered, its key is class and level, drawn over keys, and its count is never cut to the map's count.
5. When the quest's player kills a placed or returned unit of a hunt's key, the hunt counts it; it ends at its count.
6. When the session reward page draws, gold shows its picture and number, experience XP and its number.
7. When an item cell past the second follows gold or experience, it shows Upgrade and magic; the chosen shows Selected.
8. When a town, campaign or single-player map Inn shows a reward, it keeps its reward rows and draws no cells.

## Code

| kind | its one builder | change |
|---|---|---|
| offer generator | `pkg/sim/innquest.go:174` OpenInn | conditions as gates data (`innGates` :288), block 1 at :356 |
| quest record and kill count | `pkg/sim/innstore.go:39` InnQuest; `pkg/sim/innarrival.go:212` innKillDeath | a hunt's Subject holds the unit key (class word OR level << 8), not the class: the session quest record in a SAV changes |
| map Inn data | `pkg/mapload/inn.go:16` InnPlacements | level bytes, Units value, +0xa60 players |
| session Inn page and reward grid | `pkg/game/innquestpage.go:363` rewardCell | picture, rows, points per cell; reached only by the session profile's quest cards (`missionshop.go:228`, `innquestpage.go:32`) |
| room seat caption | `pkg/ui/roompage.go:279` drawRoomCaption | one placed caption kind |
| text row source | `pkg/game/installtext.go:132` mainWord | rows 0x2e, 0x161, 0x162, 0x163 |
| picture loader | `pkg/game/inventory.go:629` loadInventoryGoldIcon | money.16a frame 0 |
| install build rule | `pkg/game/table.go` setProfileRules | RU block 3 owner test as profile data |

## Proof

| test | rules |
|---|---|
| `TestSessionInnGatesRefuseOffersAndHuntCountsEveryKill` | 1, 2, 3, 4, 5 |
| `TestSessionInnBlocksOfferAndSettleEveryKind` | 1, 3, 4 |
| `TestSessionInnRewardGridPaysTheMarkedCellOrKeepsTheList` | 6, 7 |
| `TestMapInnQuestsSurviveMissionSaveAndPayOnce` | 8 |

Release tests at the release: none names the session Inn; `TestRelease` witnesses of the session map and town pages.

## Open debt

- The Medium readings and the unread terms stay in DIV-5310; the reward list order stays in DIV-6231.
- A returned group member keeps its level: the session Outpost pass re-creates it under its own id
  (`pkg/sim/outpost.go:321`, `pkg/sim/createactor.go:47`). A unit created any other way has no level byte and
  never counts toward a hunt; owner question q-1914-hunt-later-units.
