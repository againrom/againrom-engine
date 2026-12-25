# Every Inn quest kind on a session map, and one reward chosen at hand-in

## Result

On a second-game session map an Inn now offers all ten kinds of quest where the map allows them: kill a group,
intercept a unit or a group on its way to the Inn, raise and bring zombies, skeletons or ghosts, defeat a hostile
player and carry a message in time join the hunt, kill, escort and parcel quests. Each kind finishes, fails or is
withdrawn on the events the original uses. Each offer's reward is set when it is offered. On return the Inn shows the
reward list three to a row; the player marks one cell or none, and an unmarked list waits for the next visit.

A single-player or campaign map Inn's reward list for an escort or parcel now reads gold, experience, then the
items, and its last item is the enchant row, which today gives that item unchanged.

## Authority

- Owner: «Надо доделать 10. И выбор награды», «Делаем по исследованию в игру».
- Owner ruling «Multiplayer inn quests».
- Owner: «есть награда "улучшение", мы это сделаем?»; DIV-6231 keeps its effect Unknown.
- R2-ENGINE-3850, 3851, 3854: candidates, stored fields and reward of blocks 1 to 10.
- R2-ENGINE-3852, 3853, 3786: the Inn's periodic checks and the kill tail's events and credit.
- R2-ENGINE-3855, 2342, 2369: the reward grid, one cell or none, the clamp and the enchant entry.
- R2-ENGINE-3856: card picture and About section by kind. DIV-5310 keeps the unread terms.

## Rules

1. When a session Inn builds offers, it runs blocks 1 to 10 in order, one draw each, skipping a named target.
2. When a block offers, the reward is the claims' arithmetic: kill 2x, group 5x, intercept 3x, raid 6x, rival 10x.
3. When a group's last member dies credited to the quest's player, a group kill or raid finishes.
4. When an intercept or raid target dies credited to anyone else, the quest is withdrawn.
5. When an intercept unit or a raid member stands within the giving Inn's radius, the quest fails.
6. When enough units of a summons quest's class stand at the giving Inn, it finishes and they fall.
7. When a hostile owner's last unit dies credited to the quest's player, a rival quest finishes.
8. When a finished quest's list shows, its cells stand three to a row: gold, experience, items, enchant last.
9. When the player exits with one cell marked, that entry is paid and the list and quest are removed.
10. When the player exits with no cell marked, the list and the quest stay for the next visit.
11. When any map Inn lists rewards, single-player and campaign maps included, the order is gold, experience, items.
12. When any map Inn's list holds a prize item, its last item is the enchant entry and pays that item unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| offer generator | `pkg/sim/innquest.go:150` OpenInn | blocks 3, 4, 5, 7, 8, 9 as cases; rewards per block |
| map Inn data | `pkg/mapload/inn.go:13` InnPlacements | type-6 bit 2, type-10 flags 4 and 8, 11a flags |
| quest record | `pkg/sim/innstore.go:39` InnQuest, `:63` validInnQuest | Party field; per-kind table |
| completion check | `pkg/sim/innarrival.go:212` innKillDeath, `:20` checkInnPosts | events 4, 5, 15; Inn radius checks |
| reward list | `pkg/sim/innquest.go:472` InnOptions, `:625` payInnOption | gold, experience, items, enchant last |
| Inn page | `pkg/game/innquestpage.go:37` pageRoom, `:370` questCards | reward grid as a state of the page |
| card line | `pkg/game/innquestpage.go:306` questCardText | kinds 3, 6, 8 to 11, 13 |
| notice line | `pkg/game/innquestpage.go:204` takeMarkedQuest | reward line of the one entry |

## Proof

| test | rules |
|---|---|
| `TestSessionInnBlocksOfferAndSettleEveryKind` | 1, 2, 3, 4, 5, 6, 7 |
| `TestSessionInnKillQuestFinishesAndPaysOnce` | 8, 9, 10 |
| `TestInnQuestRewardUsesTheVisitingUnitOnce` | 8, 9, 11, 12 |
| `TestSessionInnRewardGridPaysTheMarkedCellOrKeepsTheList` | 8, 9, 10 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`,
`TestReleaseInnRegistrationSAVAndNextAction`.

## Open debt

- DIV-5310: unapplied gates, block 9's r and speed term, reward cell pictures, mercenary entry, notice texts.
- DIV-6231: the enchant cell's effect waits for a read of item slots +0x38 and +0x3c.
