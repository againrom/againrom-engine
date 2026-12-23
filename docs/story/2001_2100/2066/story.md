# The score of a network game of the second game

## Result

In the Russian version the deathmatch, teamplay and arena games now count points.
A hero who kills a hero gains one, and a hero killed by a monster loses one.
An arena round also ends when a player reaches the point limit, and a window lists the players by points.
In teamplay each side has a rune, and bringing the other side's rune home pays points to the whole side.
The player list shows everyone's points during play.

## Authority

- Task direction: the competitive modes count points as the original server does.
- `R2-ENGINE-5760`: the points and the limit. `R2-ENGINE-4583`, `R2-ENGINE-5762`: the round's end.
- `R2-ENGINE-5761`: the result window. `R2-ENGINE-5615`, `R2-ENGINE-5799`: what a carrier may not cast.
- `R2-ENGINE-5863`: the runes, their start cells, their way home and their points.
- `R2-SESSION-517`: the score in the character file. `R2-ENGINE-5902`: what gives a player his side.
- DIV-6867 closed. DIV-6870 and DIV-6434 narrowed. DIV-7059, DIV-7060 and DIV-7061 new.

## Rules

1. A hero who kills a hero gains a point, an ally's hero too. A person of the map or a hired man is no hero.
2. A hero killed by a monster, a person of the map or a hired man loses a point. No other death moves one.
3. A unit whose killing hero has himself fallen costs its human owner a point, later than 50 ticks into the round.
4. In an arena the killer's points at or over the limit end the round, later than 50 ticks into it.
5. A round's end clears the points, fells each living unit of the human players and starts the time again.
6. A cooperative game, a one-player game, the first game and the English server's rules keep no score.
7. The score is session state: it is in the World's bytes and hash. Without a score both stay as they were.
8. The founder's server file gives the point limit, none below 1, and a rune's points, a stated value at least 1.
9. After a round both players see a window with its reason and the players by points; its button closes it.
10. In teamplay each player starts and returns at his side's start cell.
11. When every player has typed `#ready`, each side's rune lies at its start cell, once in a session.
12. The other side's rune goes with the hero who takes it; one's own goes back to its start.
13. A carrier less than 3 cells from his start brings the rune home: his side's players and its sum gain its points.
14. A fallen carrier leaves the rune in his bag. It goes home after 320 passes, or when the carrier is gone.
15. A carrier's scrolls do not act at the pickup, and his Teleport, Stone Curse and Invisibility do nothing.
16. The Diplomacy window's list shows each player's points before the checkboxes; a long name is cut to make room.
17. In teamplay the two bars after the players show each side's sum and its players.
18. A player starts with the points his character file holds, and the file takes his points when it is written.

## Code

| kind | its one builder | change |
|---|---|---|
| kill credit | `pkg/sim/itemattribution.go` `processNewKillCredits` | the points and the carrier's rune |
| arena round | `pkg/sim/sessionround.go` `endArenaRound` | one end for the time and the limit |
| ground sack | `pkg/sim/sack.go` `pourSack` | the runes are laid by it |
| sack pickup | `pkg/sim/sessionpickup.go` `applySackActs` | a rune is one more acting item |
| byte form | `pkg/sim/formwrapper.go` `formWrappers` | one row for the score |
| session settings | `pkg/game/sessionrules.go` `sessionRules` | two keys, one `bind` to the build |
| party seat | `pkg/sim/missionplacement.go` `PlaceMissionParty` | the side's start cell |
| menu window, chat command | `pkg/ui/menupages.go`, `pkg/game/chatgames.go` | one row each |

## Proof

| test | rules |
|---|---|
| `TestSessionScoreByGameType` | 1, 2, 3, 4, 5, 6, 7, 12, 14, 15 |
| `TestNetworkSessionCarriesARuneHome` | 7, 8, 10, 11, 12, 13, 14, 16, 17, 18 |
| `TestDiplomacyWindowKeepsPointsOffTheMarks` | 16, 17 |
| `TestNetworkSessionPlaysTheFoundersMapTimes` | 5, 9 |

Release tests at the release: the two-engine network play and the second game's session walks.

## Open debt

- DIV-6870: the result window when an arena's map changes.
- DIV-7059: a player's side goes by his seat. DIV-6434: the relations of the two sides.
- DIV-7060: where the original shows the points during play.
- DIV-7061: the rune notices' text, two owner names that raise a side's sum, the result row's format.