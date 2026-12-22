# A first-game multiplayer map delivers messages, reads chat and runs its game menu as the second game's

## Result

On a first-game multiplayer map a script message raised while a dialogue is open now waits and shows after it
closes, in the order raised, as on a second-game multiplayer map. Typed chat there follows the second game's
session rules. A window opened from the game menu closes the menu with it, and the Abort Game and End Quest pages
open with the second game's selection. Single-player first-game play is unchanged.

## Authority

- Owner: «мы переносим всю логику мультиплеера ROM2 в ROM1», «проверь что весь мультиплеер одинаковый»,
  «Да да да» (OWNER-RULINGS «Multiplayer parity»): the world rules on the map stay each game's own.
- DIV-6710: session message delivery, both games. DIV-6711: session chat, both games (`R2-ENGINE-296`, `MENU-100`).
- DIV-6712: session game menu conduct, both games (`R2-ENGINE-441`).
- DIV-6572: message 250 on a session map; its delivery now names DIV-6710.

## Rules

1. When a session map of either game raises a mission message under an open notice, it is held and shown in order.
2. When a session map's message is 250, 253 or 254, it acts at once through the second game's specials.
3. When a first-game campaign map raises a message under an open notice, it is dropped as before.
4. When a line is typed on a session map of either game, the second game's adapter reads it: no echo, no cheat.
5. When an event text is read on a session map, the session audience answers over the game's own tag rules.
6. When a window opened from the game menu on a session map ends, the whole menu closes.
7. When Abort Game or End Quest opens on a session map, its focus is the second game's row.

## Code

| kind | its one builder | change |
|---|---|---|
| session notice and report | `pkg/game/secondgamenotices.go` messagePolicy | one session row over the campaign's script channel |
| chat and audience adapter | `pkg/game/chatgames.go` chatGame; `companionreport.go` eventAudience | a session map takes the session adapter |
| session bank seating | `pkg/game/mapsession.go` newMapSession | already one: the town book's bank column decides |
| game menu | `pkg/ui/save.go` menuConduct; `pkg/game/gamefiles.go` sessionMenuConduct | the profile's session row |
| between-map carry | `pkg/game/mapsession.go` writeSession, storedParty | already one; the table's build rules stay each game's |
| objectives panel | `pkg/game/questobjectives.go` loadMissionText | already one: the objectives row is data |

## Proof

| test | rules |
|---|---|
| `TestFirstGameSessionTakesTheSessionDeliveryChatAudienceAndMenu` | 1, 3, 4, 5, 6 |
| `TestFirstGameSessionShopReadsItsOwnCapAndEvent250IsNewMission` | 2 |
| `TestConfirmationFirstFocusByProfile` | 7 |
| `TestSecondGameMenuProfileCarriesThePopup`, `TestWindowLastButtonLeavesByTheGamesProfile` | 6, 7 |

Release tests at the release: none.

## Open debt

- The first game's Diplomacy Settings window on a session map keeps three columns: its header text names no Visible
  column (DIV-6712, BACKLOG «Multiplayer parity»).
- School experience pools, class stat caps, ranged hands, stock-only carry and stored-form merge are the table's
  build rules on the map; the owner keeps the world rules each game's own (audit row 15).
- Loss entries and NPC keys read second-game sources the first-game install does not hold (audit row 18).
