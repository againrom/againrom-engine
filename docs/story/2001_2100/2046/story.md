# A fallen hero's things lie on the ground at the moment of his death

## Result

In a network game a hero who dies leaves what he wore and carried in one sack on his cell when his fall ends.
A friend or an enemy can take it while the body still lies there, and his gold stays his.
This now holds for both players at every death.
Before, the joined player's hero could lose everything without a sack at his next death.
In the first game a host whose sack was taken could vanish when he came back; now he returns.

## Authority

- Owner: the network game of both games runs by the rules of the second game's original (MP-8, DIV-5296).
- R2-ENGINE-5075 (High / Medium / Unknown): the death call bags shield, weapon and slots 1 to 12 and drops the sack.
- R2-ENGINE-2214 (High / Medium): that call comes at the end of the fall countdown, at health -10 or below,
  and stores -50 for each owner's own hero.
- R2-ENGINE-5559 (High / Medium): the sack holds no gold, has no timer and is skipped by the session pass.
- DIV-1441, the owner's rule: a death sack its cell refuses lands on nearby free ground, a session hero's too.
- R2-ENGINE-2508 (Medium) and 3041: a sack of 1024 entries or more takes no bag; its things are lost (DIV-5211).
- R2-ENGINE-2910 (High / Medium): the original destroys a refused sack. DIV-5296 records the difference.
- R2-ENGINE-782 (High / Medium): a raised unit is the caster's and carries the raised mark.
- R2-ENGINE-1864, 1865, 1866 and 3049: the order of the call, the return tick, the unit's own position.

## Rules

1. When a session hero's fall ends, the sack with all he wore and carried lies on his cell on that same tick.
2. The sack holds no gold: neither the player's purse nor the hero's own goes into it. An innate weapon stays on him.
3. A refused cell sends it to the nearest free ground; a sack on his cell takes it, and at 1024 entries it is lost.
4. His sack carries the fallen hero's mark; a hero who drops nothing marks no sack.
5. The later ticks and the return drop nothing and give nothing back; each next death drops what he then holds.
6. A hero returns with what a pickup sent to his body, and stays in the world.
7. A world's bytes written between the death and the return, read back in the same session, go on with the same hash.
8. Single-player missions, creatures and companions keep their rule.
9. A unit raised from a hero's body is nobody's hero, though it may hold his number; the caster's hero keeps rules 1-6.

## Code

| kind | its one builder | change |
|---|---|---|
| death sack | `World.dropTerminalLoot`, `pkg/sim/step.go` | keeps a session hero's purse; an empty drop marks no sack |
| a player's own hero | `World.innHero`, `pkg/sim/innquest.go` | passes over a raised or summoned unit |
| session hero test | `World.playersOwnHero`, `pkg/sim/sack.go` | new, over `innHero`; the mark, the purse and the health store ask it |
| death purse | `World.deathPurse`, `pkg/sim/terminallootcell.go` | new; the drop and the test for things to drop ask it |
| death cell | `World.terminalLootCell` | unchanged; a session hero's sack takes the path of every death sack |
| death health store | `World.corpseHealth` | -50 for every player's hero in a session, not the first alone |
| hero return | `World.returnHero` | what the body holds enters as new items |

## Proof

| test | rules |
|---|---|
| `TestNetworkHeroDropsHisThingsAtDeath` | 1, 2, 5, 6, 9; 7 on a copy that keeps the session's settings |
| `TestSessionHeroSackLandsOnHisCellOrTheNearestFree` | 2, 3, 4 |
| `TestDeathBagMergesNothingIntoASackOfTheBuildsBound` | 3, at 1024 entries |
| `TestSessionPassKeepsAFallenHeroesSack` | 4 |
| `TestTerminalLootRelocatesBlockedOriginAcrossProducers` | 8 |
| `TestMainCharacterCorpseStartsAtMinusFifty` | 8 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- Whether a hero whose body was raised can return: DIV-5292. The engine offers no return then.
- Durability of the dropped things: DIV-5296, the run R2-ENGINE-5075 names.
- The quest papers of a taken sack go to the host's hero in a network game: a research question in the review report.
