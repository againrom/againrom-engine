# The first game's session keeps Inn quests in the world, picks up with P and reads its shops' own limits

## Result

In the first game P now picks up the sacks around the selected heroes, as in the second game, and no key patrols.
On a first-game multiplayer map each shop keeps its own goods, drawn up to the price limit its map gives it.
Every first-game map, and a second-game map without a level, admits every character.
Script message 250 on a multiplayer map of either game shows New Mission instead of a dialogue page.

An Inn a mod places on a first-game multiplayer map keeps quests in the world; its page is not built yet.

## Authority

- Owner: «мы переносим всю логику мультиплеера ROM2 в ROM1»; board answers on the remainder (OWNER-RULINGS
  «Multiplayer parity, remainder» and «Script message 250»).
- DIV-5312: the first game's session Shop and Inn, rewritten to the owner's rule.
- DIV-6570: a map without a level admits every character, in both games.
- DIV-6571: P picks up sacks in the first game; the patrol order has no key.
- DIV-6572: message 250 on a session map is New Mission in both games.
- ALM-CLS-037: a first-game Shop record's signed word at +0x06 times 1000 is its stock value cap.

## Rules

1. When a hero of either game enters an Inn kind on a session map, its quests live in the world's common records.
2. When a first-game world holds Inn records, its byte form carries them; a second-game world's bytes are unchanged.
3. When a first-game map's unit records are read for Inn roles, none is found; the second game reads its flags.
4. When a first-game session hero opens a Shop, that Shop's stock is its own, drawn at its record's cap times 1000.
5. When a map has no level, or a first-game map is chosen, every character may enter it.
6. When P is pressed in the first game, the selected heroes collect sacks as in the second game.
7. When message 250 arrives on a session map of either game, New Mission shows; on a first-game campaign map, a page.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn records | `pkg/sim/innstore.go` innRecords, World.inn | moved out of the second game's script state; profile row innDeliveries removed |
| World byte form wrapper | `pkg/sim/formwrapper.go` formWrappers | one wrapper for the Inn records of a world without a second-game section |
| building kinds | `pkg/sim/buildingvisit.go` firstGameBuildings | the second game's Inn kinds as data rows |
| Inn placements | `pkg/mapload/inn.go` InnPlacements; `spawn.go` UnitKeys.innRoles | game files row removed; roles by keys row |
| session Shop stock | `pkg/game/missionshop.go` chapterVisits.stock, mapWorld.perStructure | the map Shop's cap; per building in every session |
| map level admission | `pkg/game/maplist.go` mapLevel; `levelbounds.go` refusal | level 0 admits; first store row reads the bounds |
| mission key rows | `pkg/ui/missionbindings.go` missionBindings | the P row is pickup in every profile |
| mission message policy | `pkg/game/secondgamenotices.go` messagePolicy | a session map reads the second game's specials column |

## Proof

| test | rules |
|---|---|
| `TestFirstGameSessionInnOffersPaysAndKeepsItsQuestsInTheWorld` | 1, 2 |
| `TestSessionInnKillQuestFinishesAndPaysOnce` | 1 |
| `TestCollectRingCellNeedsTheTakersFootprintOpen` | 6 |
| `TestFirstGameSessionShopReadsItsOwnCapAndEvent250IsNewMission` | 3, 4, 7 |
| `TestSessionShopDealsWriteTheFileOncePerFifteenSeconds` | 4 |
| `TestFirstGameEntryAndMapChoiceKeepEveryMap` | 5 |
| `TestSecondGameMapChoiceRefusesMapsOutsideTheBounds` | 5 |
| `TestMissionBindingsReadTheSamePhysicalAndNamedKeys` | 6 |
| `TestMissionPickupKeyUsesTheProfileAndSpeaker` | 6 |

Release tests at the release: none.

## Open debt

- The first game's session Inn page of our own make from first-game pictures: the first game's text holds no quest
  card, region, Get or About rows, so the page needs authored words in both locales (BACKLOG «Multiplayer parity»).
- Where a first-game map stores a level an editor sets: its type-0 names no level word (DIV-6570).
- Audit items 5 to 7 (death lines, ordered message delivery, chat and audience), 13 (session bank seating),
  14 (game menu), 15 (carry between missions) and 18 (objectives): BACKLOG «Multiplayer parity».
