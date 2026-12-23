# A player joins a network game while its map runs

## Result

You can now enter a network game whose map is already being played, with your own character.
If the link breaks, or you leave by the menu or through the Church, you join again the same way.
The host starts his map without waiting for you and plays on while you enter.
Before, the host took one player once, before the map, and nobody could come later or come back.
A game that is full, or whose map has just ended, tells you so in the connection window.

## Authority

- Owner, multiplayer parity remainder: a player joins, leaves and joins again while the map runs.
- `R2-ENGINE-5992`: who comes back enters as at a first join; nothing hands back his old place.
- `R2-ENGINE-5613`, `R2-ENGINE-5857`, `R2-ENGINE-5617`: the leaves, and the window they lead to.
- `R2-ENGINE-529`, `R2-ENGINE-6143`: the search for a free cell, and the team's start cell in team play.
- `R2-ENGINE-5995`, DIV-7208: a player without the host's map is sent it first.
- DIV-6516: two places; each machine runs the whole World. DIV-6913 and DIV-5260 are closed.
- DIV-7251: what the others see at an entry is unread. DIV-7252: who comes back too soon waits.

## Rules

1. When a map of a network game runs with one player on it, another player who joins its address enters it.
2. When he enters, both Worlds are equal after every turn, and his orders move his hero on both machines.
3. When a player who left in any way joins again at once, he waits for his old hero to go and has one hero.
4. While a player leaves or enters, the host's map runs on and his hero goes on fighting.
5. When a player's program or mods differ, his connection window names the difference and the host plays on.
6. When both places are taken, or another player stands at the door, the window says there is no free place.
7. When the host presses Create alone with an address set, his map starts at once and can be joined.
8. When the host has no player yet, the lobby and the map choice let him start; with one, once he has the map.
9. When the map changes while a player is entering, he goes on to the next map with the host.
10. When a player at the door does not take the map for 15 seconds, the door is free again.

## Code

| kind | its one builder | change |
|---|---|---|
| World byte form | `MarshalBinary` in `pkg/sim/binary.go` | unchanged; `RestoreSession` puts the session's words beside it |
| start and entry of a party member | `mintMember` in `pkg/mapload/start.go` | shared by the map start and `EnterMember` |
| seating of a human player | `seatHumans` in `pkg/game/missionentry.go` | one player beside those already seated |
| connection of two players | `netTransport` in `pkg/game/nettransport.go` | one writer; turns go before the parts of a running map |
| turn schedule | `turnSchedule` in `pkg/game/lockstep.go` | a player enters at a turn both machines name |
| file sent over the network | `NetMapFile` in `pkg/game/netmapfile.go` | also carries the running map |
| place where a host takes players | `netDoor` in `pkg/game/sessionjoin.go` | the lobby and the running map take from one |

## Proof

| test | rules |
|---|---|
| `TestAPlayerEntersAndReentersARunningMap` | 1, 2, 3, 4, 7 |
| `TestARunningMapRefusesAnotherBuildAndAThirdPlayer` | 5, 6, 7, 9, 10 |
| `TestAJoinedPlayerIsSentTheHostsMap`, `TestACharacterPastHisFileIsKeptWhole` | 8 |

## Open debt

- No test joins with other mods, in team play, or over a slow line.
- The hold of the host's map at an entry is measured on a made map only, not on one of an install.
