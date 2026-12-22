# A network game of the second game plays by its server file

## Result

A two-player game of the second game now plays by the server file of the player who created it.
When a map's time is up, both players move to the next map of the list by themselves.
In the Russian version the last minutes are counted down, and an arena round ends by its time.
In its deathmatch and teamplay some scrolls work at once on the hero who picks them up.
Its competitive maps put out strong scrolls of their own.

## Authority

- Owner direction: the network game of the second game follows the original's server.
- `R2-ENGINE-4566`, `R2-ENGINE-5615`: the pickup. `R2-ENGINE-4447`, `R2-ENGINE-5621`: the scroll sacks.
- `R2-ENGINE-5610`: Heal and Drain Life. `R2-ENGINE-5616`, `R2-ENGINE-4581`: the map's time.
- `R2-ENGINE-4582`, `R2-ENGINE-5617`: the countdown, the pages closed. `R2-ENGINE-4583`: the arena round.
- `R2-ENGINE-1909`: the return in an arena.
- DIV-6867 to DIV-6871 new; DIV-6433, DIV-6434 and DIV-6410 narrowed.

## Rules

1. In deathmatch and teamplay a scroll of the five names casts on its picker at its record's power and is gone.
2. There a Quest Meta item raises the five skills by five times its digit, up to 100, and is gone.
3. In the other game types, and for other items, a pickup fills the bag as before.
4. Outside cooperative play the sack pass adds one SuperScroll sack, or none when its one cell refuses it.
5. A blessed caster's Heal and Drain Life take the spell's base and spread times four.
6. Both peers play each map by the game type and times the host's server file gave when the game was created.
7. Past a map's time both peers leave it at the same tick, and the list's next entry starts by itself.
8. An entry with no number, or under one minute, has no limit; the entry after the last is the first.
9. In cooperative and arena games the time left is shown each minute below eleven and each 15 s of the last.
10. When an arena round's time is up, each living unit of the human players falls and the next round starts.
11. Rules 1, 2, 4, 5, 9, 10 and 13 hold under the Russian profile alone.
12. A session's end or map change closes every page over the map on both peers, a stopped peer's too.
13. A hero who returns to an arena keeps his whole experience.
14. When a player's game lacks the map, the session ends and both players are told why.

## Code

| kind | its one builder | change |
|---|---|---|
| sack pickup | `pkg/sim/sackpickup.go` `pickUpSack` | after the take, acting items are used up |
| session sack pass | `pkg/sim/sack.go` `sessionSackPass` | the scroll sack and the limit both ways |
| spell amount | `pkg/sim/spell.go` `payloadPair` | one pair for damage, Heal and Drain Life |
| spell arm | `pkg/sim/spellarms.go` | duration and magnitude by power as row data |
| session settings | `pkg/game/sessionrules.go` `sessionRules` | game type, arena time and map list in one read |
| network start | `pkg/game/netsession.go` | the host's rules travel; the next map starts by itself |
| world pass, hero return | `pkg/sim/innarrival.go`, `pkg/sim/heroreturn.go` | the arena round; its return keeps experience |
| session end on screen | `pkg/ui/gamemenucontext.go` `stepNetSession` | one poll on every screen, one close of all pages |

## Proof

| test | rules |
|---|---|
| `TestSessionPickupActsOnThePicker` | 1, 2, 3, 11 |
| `TestSecondGameSessionSackPassCullsAndSpawns` | 4, 11 |
| `TestSessionBlessBlowAndSpell` | 5, 11 |
| `TestNetworkSessionPlaysTheFoundersMapTimes` | 6, 7, 8, 9, 10, 12, 13, 14 |
| `TestLoadReturnControlsRemainUnchanged` | 12 |
| `TestMultiplayerSessionGameType` | 6 |
| `TestCorpseRulesBelongToTheSecondGameBuilds` | 11 |
| `TestSectionsListsEachNameOnceInFileOrder` | 8 |

Release tests at the release: the two-engine network play and the second game's session walks.

## Open debt

- DIV-6870: the arena's score, score limit and result window; no claim states what a kill scores.
- DIV-6867: Slow in deathmatch and teamplay, and the teamplay runes, which the engine does not have.
- DIV-6869: the countdown's sound. DIV-6868: a map played alone has no time.
- DIV-5295: the return in deathmatch and teamplay is still the cooperative one.
- A shop, an inn or a popup stops both worlds of a network game while it is open, as before; the time stands too.
