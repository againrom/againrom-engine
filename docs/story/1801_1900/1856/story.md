# A creature finishes the cast it started and casts its new pick next

## Result

A spellcasting creature that picks another spell while it is still winding up a cast now finishes the cast it
started and casts the new pick next, instead of ignoring the pick. A pick made while the creature rests after a cast
that is not repeated is cast once the rest ends, instead of being forgotten. A save made during either moment keeps
the cast being made apart from the pick, so both go on the same way after loading.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 1.
- `AI-1093`: the cast in flight lives in actor `+0x54`, `+0x58`, `+0x5c`, `+0x60`/`+0x61`, `+0x64`, `+0x6c`,
  `+0x136`; the release reads only them; a draw during the cast writes order fields read after recovery.
- `AI-376`, `MAGIC-240`: a hit rewrites the retained order (byte `0x60`), a started cast runs on.
- `AI-764`, `AI-762`: the draw is made in a recovery too and its kind is read at the first progress-0 pass after it.
- `SAV-UNITPROG-156`, `SAV-DEADLOAD-125`, `SAV-1066`: the actor fields and the raw order block a SAV carries.
- DIV-2032, DIV-2035, DIV-1727 narrowed; DIV-5867 opened.

## Rules

1. A creature's hit during the wind-up rewrites the retained order; the cast in flight releases on its own operands.
2. The next install casts the rewritten order.
3. A creature's hit during a recovery that holds no order is cast after that recovery, not dropped.
4. SAVE writes the cast in flight in the actor fields and the order's operands in the order block.
5. LOAD takes the cast in flight back from the actor fields and the loaded world continues as the saved one.

## Code

| kind | its one builder | change |
|---|---|---|
| actor cast state | `pkg/sim/actorcast.go` `ActorCast` on the book record, holdFlight, installFlight | held apart from the order once a draw rewrites it; the release, facing and lost-target test read it; byte-form section 150 |
| AI draw during a cast | `pkg/sim/castrequest.go` replaceRetainedCast, orderAfterRecovery | the wind-up rewrite; a one-shot recovery's hit becomes a retained recovery |
| creature SAV record writer | `pkg/game/savactionwire.go` projectCurrentCastWire | actor fields from the cast in flight, order block from the order |
| SAV creature reader | `pkg/game/savactionwire.go` readCurrentCastFlights, from restoreOriginalActions | the cast in flight from `U54`, `U5C`, `U60`/`U61`, `U64` |
| action continuation | `pkg/sim/actioncontinuation.go` Actions, restoreActions | `Flight` carried in memory, not in the supplement |

## Proof

| test | rules |
|---|---|
| `TestAHitDuringTheWindUpRewritesTheOrderAndTheCastInFlightRunsOn` | 1, 2 |
| `TestAHitDuringAOneShotRecoveryIsCastAfterTheRecovery` | 3 |
| `TestASAVCarriesTheCastInFlightInTheActorFields` | 4, 5 |
| `TestCastRequestRecord`, `TestADrawRunsWhileTheCreatureCastIsPending` | 1 |

Release tests at the release: `TestReleaseCreatureArmedCastSaveColdLoad`,
`TestReleaseCreatureSpellSaveColdLoadCastsNext`, `TestReleaseCreatureRetainedCastEndsAtAMissingDraw`, EN and RU.

## Open debt

- DIV-2032: a computer mage's full-book draw in a one-shot recovery; DIV-5867 (kept): that order's release-tick wait and
  its actor fields. DIV-2035: an original load of an engine-written armed order.
