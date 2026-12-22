# A session map's quests finish, fail and pay their reward, with notices

## Result

In a second-game session, a taken kill quest finishes when the player's units kill its named creature, and a hunt
when they have killed its count of the creature type. Escorts, parcels and messages finish and fail as before. A
finished quest is handed in by entering the Inn that gave it: gold, experience and prize items are paid once, and
the Inn offers again. A failed quest pays nothing and the Inn offers again. The message lines say when a quest is
completed, failed and paid.

## Authority

- Owner: «задание взяли -- можно отказаться, за задание есть награда ... все это надо прям сделать»; «save / load
  Отсутствует как таковой в мультиплеере».
- R2-ENGINE-3786: kind 1 finishes on the kill of its unit by its player, kind 2 counts kills of its class to its count.
- R2-ENGINE-2342, R2-ENGINE-2341: the reward list at the giving Inn; gold 250 x clamped reward over 250.
- DIV-5310: what is built (this story) and what remains.

## Rules

1. A kill quest finishes when a unit of its player kills the named creature.
2. A hunt finishes when units of its player have killed its count of the creature type.
3. Entering the giving Inn with a finished quest pays its gold, experience and fitting prize items once.
4. After a paid or failed quest the Inn offers again; a failed quest pays nothing.
5. The message lines post a completed, a failed and a reward line once for each quest.
6. A kill offer's reward is a hundredth of the hero's experience total.

## Code

| kind | its one builder | change |
|---|---|---|
| quest state record | `pkg/sim/innstore.go:39` InnQuest | `Progress` count of kills |
| completion test | `pkg/sim/innarrival.go:154` next to the escort test | kill and hunt arms of the death pass |
| reward payment | `pkg/sim/innquest.go:407` payInnOption (purse, experience, pack) | ChooseInn and `InnHandIn:431` call it |
| message line notice | `pkg/game/innquestpage.go:115` over `pkg/ui/messageline.go:164` PostMessage | settled and reward lines |
| QUESTS panel | `pkg/game/innquestpage.go:94` showTakenQuests | unchanged; the feed also announces |
| hand-in at the Inn | `pkg/game/missionshop.go:208` OpenMissionShop | `handInQuest:137` before the page reads the pack |

## Proof

| test | rules |
|---|---|
| `TestSessionInnKillQuestFinishesAndPaysOnce` | 1, 2, 3, 4, 6 |
| `TestSessionInnFailedEscortPaysNothingAndOffersAgain` | 4 |
| `TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne` (the failed notice) | 5 |

Release tests at the release: `TestReleaseSecondInnHire*`, `TestTavernInterior*`.

## Open debt

- Reward choice page, install rows for the three lines, kinds 8 to 13: DIV-5310.
