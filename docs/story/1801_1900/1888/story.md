# A creature's cast approach holds its cast

## Result

A creature that decides to cast at a foe beyond its spell's reach now walks into reach even when it was only
turning toward that foe or standing idle beside it. While it walks, its order is the cast: a save made then
records the cast, its target or cell, the spell and its reach. When the creature cannot find a route, the cast
ends and the creature chooses again from the foes within reach, standing idle on its foe when none is near.
In the second game a cast approach holds its cast the same way and ends on a refused route.

## Authority

- `MAGIC-569`: a kind-8 approach holds `ord+8` = 8, `ord+0x28` = target, `ord+0x14` = Spell `+9`; kind 9 the cell.
- `AI-1163`, `MAGIC-239`: a refused route ends the cast state in `ord+8` = 0 and the reacquisition `R0004`.
- `R2-ENGINE-543`: the second game's prepared byte 8 or 9 approaches when out of range.
- DIV-5847 narrowed to the victim kept beside the cast; DIV-2033 edited; DIV-6078 new (second game).

## Rules

1. An armed cast approach holds the pending kind 8 at a unit or 9 at a cell, with its target or cell and Spell.
2. Arming a creature's approach ends a held acquisition turn or idled pick, and the creature walks.
3. A refused route search during an approach clears the pending kind to 0 and ends the cast.
4. The refused-route answer then reacquires; with no foe in reach the pursuit idles on its victim.
5. A SAVE mid-approach writes the pending kind, target, Spell and the Spell's reach in the order record.
6. In the second game an armed approach holds the same kind, and a refused route search clears it.

## Code

| kind | its one builder | change |
|---|---|---|
| sim order model (pending kind) | `pkg/sim/orderstate.go` `orderState`, `castKind`, `CastOrderKind` | the book record's aim gives kind 8 or 9 |
| creature cast decision | `pkg/sim/creaturecast.go` `armCastApproach`; `orderAcquire`, `idlePick` | the cast's kind replaces the attack's |
| mover (approach walk) | `pkg/sim/creaturecast.go` `castApproachEntry`, `pkg/sim/step.go` | none: walks once the flags are clear |
| refused-route answer | `pkg/sim/combat.go` `answerRefusedPursuit` | drops the armed approach first |
| SAV order writer | `pkg/game/savactionwire.go` `projectCurrentCastWire` | order `+8` from `PendingCastKind` |
| SAV cast rows | `savactionwire.go`, `pkg/game/savactoractions.go` | order `+8` from `CastOrderKind` |

## Proof

| test | rules |
|---|---|
| `TestACreatureCastApproachHoldsItsKindUntilARefusedRouteClearsIt` | 1, 2, 3, 4, 6 |
| `TestOrderStateQueriesAgreeOnApproachAndPendingKinds` | 1 |
| `TestRetainedCreatureBookCastSAVRetention` | 5, 6 |

Release tests at the release: `TestReleasePlayerCastApproachSaveColdLoad`.

## Open debt

- DIV-5847: what the original keeps at `ord+0xc` and in the parent state during the approach.
- DIV-6078: no second-game claim on the refused approach route.
- Owner-accepted, no debt: DIV-5847.
