# One player leaves a network game and the others play on

## Result

In a network game of either game a hero can use the Church to leave the session.
His character is saved, his units leave the map one to two seconds later, and he sees Create or Join Game.
The other players go on on the same map. The host also plays on when the other player leaves
through the menu or loses his connection. When the host himself leaves, the game ends for all, with a notice.

## Authority

- `R2-ENGINE-5252`, `R2-ENGINE-3083`, `R2-ENGINE-4587`: the Church marks the unit's owner; the removal's tick.
- `R2-SESSION-671`, `R2-ENGINE-5613`: the hero is written, the units go, the session window opens, no message.
- `SESS-248`: the first game's TCP/IP mode has the same rule and timing.
- `DIV-5311`, `DIV-6516`: the rows this story settles or narrows.

## Rules

1. A unit that uses the Church in a network session marks its owner; every engine takes him out at one tick.
2. The removal comes 28 - p ticks after a mark at tick phase p, and 29 after phase 15, in both games.
3. His heroes, hired men, summoned units and bodies go with their things; sacks, effects and script marks stay.
4. His character is written once before his units go, also when he falls on that tick; then the session window opens.
5. The others play on with equal worlds, see no message, and no longer see him in the player list.
6. The menu's leave and a lost link take a player out by the same command; the host plays on.
7. When the host leaves or his link is lost, the session ends for all with today's message.
8. After the other player left, the host's next map opens for his character alone, and the Church works there.
9. In a game entered alone the Church and the leave command do nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| player's leave | `pkg/sim/playerleave.go` leavePass | new: mark, pass and removal; every cause gives the one mark |
| structure use | `pkg/sim/structureuse.go` applyStructureUse | kind 66 marks the user's owner |
| world command | `pkg/sim/command.go` LeaveSession | new kind |
| turn schedule | `pkg/game/lockstep.go` turnSchedule | the set of players may shrink; the host ends it |
| session end | `pkg/game/lockstep.go` tellSessionEnd | the end of a player taken off the map |
| character write | `pkg/game/heroreturn.go` settleHeroFall, `pkg/game/mapsession.go` endSession | called by the pass |
| next map | `pkg/game/netsession.go` netGame | a host alone |
| screen after a map | `pkg/ui/flow.go` goNoticeDest | the session window over the character list |

## Proof

| test | rules |
|---|---|
| `TestOnePlayerLeavesAndTheOthersPlayOn` | 1, 2, 3, 5, 6, 9 |
| `TestTheChurchTakesOnePlayerToTheSessionWindow` | 1, 2, 4, 5, 7, 8 |
| `TestLockstepReportsFirstDivergedTurn` | 7 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- `DIV-6914`: whether bodies and controlled units are in the original's list of the player's units is unread.
- `DIV-6912`: the tick of the original's removal after the menu's leave and a lost link is unread.
- `DIV-6913`: nobody can join the host's game while its map runs.
- `DIV-3690`: the Church in a game of one player exports no character.
