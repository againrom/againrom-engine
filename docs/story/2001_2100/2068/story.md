# A save of a mission in play keeps the last things it lost

## Result

In both games a save now keeps whether the turn trace and the script trace are switched on, and a load puts them back.
In the first game a save also remembers the last spell a mage cast from his book and the way a hired catapult faces.
When an older save holds two units with one number, a script now acts on the same one as in the original.
A hero who won his mission in the middle of a blow takes no weapon and no shield in the town shop until the next
mission or a load, as in the original.

## Authority

- `SESS-235`, `TRIG-216`, `R2-ENGINE-3244`: SAVE writes the two trace flags and LOAD restores them.
- `SESS-235`: a mission end keeps the cheat unlock and the trace flags; the second game is assumed to do the same.
- `UNIT-373`, `MAGIC-377`, `SAV-1254`: a book cast's Spell stays with its caster past the recovery.
- `SAV-1940`: the fields a new area and a new transport get; the area flag is 1.
- `SAV-1954`, `AI-449`, `MOVE-119`: the facing and the order byte of a hire, and the lists a number is looked up in.
- `UNIT-BIND-131`: the last actor added under a number answers for it.
- `MAGIC-901`: a waiting point effect is applied once more to a torn down body that has an owner.
- `SHOP-101`, `SHOP-345`: the shop figure refuses a weapon and a shield while the last draw state is a strike.
- `UNIT-697`: a carried person keeps his number (DIV-241, open).

## Rules

1. When a trace is switched on, SAVE writes it and LOAD switches it on; both games, in a mission and in town.
2. When a book cast has ended, the save holds its Spell until the next cast; a scroll or a weapon's spell clears it.
3. When a siege engine is hired, its record holds a facing in both bytes and 1 in the order's byte.
4. When several loaded actors hold one number, a script's lookup gives the last one: the dead first, then each Player's.
5. When damage in flight reaches a torn down body that has an owner, the body's health falls; with no owner it stays.
6. When a mission ends in a member's blow, shot or cast, he takes no weapon or shield in the shop; a LOAD ends that.
7. When a mission ends, the next one keeps the unlock and both traces; both games. A network session carries nothing.
8. When a trace runs, Alt+D or Alt+T switches it off without the unlock (DIV-7065).

## Code

| kind | its one builder | change |
|---|---|---|
| trace switches of a campaign; cheat state over a mission end, Alt letters | `pkg/game/traceflags.go`; `pkg/game/chatcommands.go` carryUnlock, debugLetter | one type for the mission, the town and the trailer; one rule for both games, a running trace goes off |
| loaded action links; rows a World carries across SAVE and LOAD | `pkg/game/savloadedlinks.go`; `pkg/game/worldcarriers.go` | U64 comes from the World's held Spell; two rows: town trace flags, held Spells |
| book cast | `pkg/sim/spell.go` stepBookCasts | notes the Spell; `pkg/sim/heldspell.go` holds it |
| Mover and Order of a constructor | `pkg/sim/moverbytes.go` | the hire's facing, ConstructorOrder |
| new area record | `pkg/game/savarea_current.go` | the area flag is 1 |
| saved number lookup | `pkg/game/originalactorregistry.go` numbered | the last holder in list order |
| point effect landing | `pkg/sim/spelldelivery.go` applySpellDelivery | damage on a torn down body |
| town state of a member | `pkg/game/townkept.go` | the strike of the last tick; asked by the shop's one use routine |

## Proof

| test | rules |
|---|---|
| `TestSaveKeepsWhatPlayLeft` | 1, 2, 3, 5, 6 |
| `TestSavedNumberNamesItsLastHolder` | 4 |
| `TestMoverBytesRecordGame` | 3 |
| `TestTheUnlockLastsIntoTheNextMission` | 7, 8 |
| `TestSaveAfterLoadWritesLoadedActionLinksUnderNewKeys`, `TestSaveAfterLoadWritesBookCastRecovery` | 2 |

Release tests at the release: none.

## Open debt

- DIV-2540, DIV-3330, DIV-938: the second game follows first-game claims; no claim of its own was read.
- DIV-241: a carried person still loses his number; a saved unit finds its map record by that number.
- DIV-1719: every hire faces the same way, because the town has no random stream.
- DIV-1813: a map that gives two units one number is still refused.
- DIV-938: whether the caster learns from damage on a torn down body is not read.
- DIV-6677: a loaded effect that the writer cannot bind keeps its old record.
- Owner-accepted, no debt: DIV-1719, DIV-6677.
