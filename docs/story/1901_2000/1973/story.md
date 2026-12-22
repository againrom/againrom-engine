# The first game's multiplayer session runs the second game's monster return and character write

## Result

On a first-game multiplayer map a monster group comes back as in the second game: sixty passes after its last member
falls, each member under its own identity on its own cell, with no new body beside the old one. An experience award
on a first-game multiplayer map writes the character file as in the second game, at most once in fifteen seconds.
W already toggles the QUESTS card on a first-game multiplayer map. The Inn, quests, rewards, per-building shop stock
and the remaining session differences are not carried yet and are listed below.

## Authority

- Owner: «мы переносим всю логику мультиплеера ROM2 в ROM1», «Да да да»: outposts and experience
  between missions follow the second game; world rules on the map stay each game's own.
- DIV-5303: the first game's session monster return is now the second game's (DIV-5300, DIV-5301).
- R2-ENGINE-2170: a session's experience award writes the character file after more than 15 seconds.
- DIV-6348: W toggles the QUESTS card on every map that has it, a first-game multiplayer map included.

## Rules

1. When a session monster group falls, in either game, it returns 60 passes later, each member on its own cell and id.
2. When a member's cell is taken, that member waits for a later pass, in either game.
3. When the player's unit gains experience on a session map, in either game, the file is written after a 15 s gap.
4. A shop deal on a first-game session map keeps its 15 s write gap, which an experience write also starts.

## Code

| kind | its one builder | change |
|---|---|---|
| Outpost return row | `pkg/sim/outpost.go` DeclareOutposts, outpostDue, recreateOutpostMember | the first game's row removed; one return for both games |
| session character write | `pkg/game/mapsession.go` mapSession.awarded | the game files row removed; the session writes in both games |

## Proof

| test | rules |
|---|---|
| `TestSessionOutpostsReturnAGroupOnceEveryMemberIsDown` | 1 |
| `TestSessionOutpostsReturnAMemberOnlyOnceItsCellIsFree` | 2 |
| `TestSessionMonsterGroupReturnsAfterTheDelay` | 1 |
| `TestSessionExperienceWritesTheFileAfterMoreThanFifteenSeconds` | 3 |
| `TestSessionShopDealsWriteTheFileOncePerFifteenSeconds` | 4 |

Release tests at the release: none.

## Open debt

- Inn, quests, rewards (audit item 1), per-building shop stock (item 2) and session bank seating (item 13): the Inn
  records are second-game script state bound to the script dialect in the World binary; owner decision on the save
  surface and on the Inn page art a first-game install lacks.
- Message delivery, death lines and chat (items 5 to 7): the first game's script raises messages by latches only.
- Keys (8), level refusal (9: first-game maps carry no level word), game menu (14), carry between missions (15),
  objectives (18): owner questions in the review notes `review/story1973-mp-parity/FIX-NOTES.md`.
- Item drop on death (11) and the sim profile (16, 17): world rules, kept each game's own by owner direction.
