# One cast approach serves both games, each game's way a row of data

## Result

Nothing changes for the player. A caster told to cast at a unit or a spot out of reach walks into reach in each game
exactly as before, and saves keep the same bytes. The walk into reach is now built in one place for both games; the
first game and the second game differ only in a short row of settings that the place reads.

## Authority

- Owner, card `q-arch-audit-b468`: «Пять хотфиксами, подход историей»; in chat: «Да, все делаем».
- Owner: one builder per kind; the first game is a reduced second game, so the one builder takes the second game's
  shape and the first game is profile data. Architecture work: counts 0, no player-visible change.
- Audit `arch-audit-b46840c7`, row 5 and «Detail for the top kinds» item 5: the cast approach per game, two bodies.

## Rules

1. In the first game a cast at a unit out of reach enters the pursuit of its target, without a move-order re-aim.
2. In the first game a cast at a cell out of reach walks to the cell, and arming it ends a walk toward another point.
3. In the second game a walking caster's move order stays on the target's cell, re-aimed each step; there is no entry.
4. In the second game a cast at a cell is carried by the caster's own order, and arming it ends no walk.
5. The approach has one body; the game reaches it only through its profile's row, and the row holds no function.

## Code

| kind | its one builder | change |
|---|---|---|
| cast approach | `pkg/sim/creaturecast.go` castApproachEntry, armCastApproach, walkApproach over `castApproachRow` | one body over the row's three choices; `castApproachRules`, `castApproachEntered`, `castApproachOwnWalk` and `enteredCastApproach` removed; `aimCastWalk` is the arm check in armCastApproach |
| pursuit entry | `pkg/sim/pursuitsearch.go` pursue, `pursuitEntry` | unchanged |
| move order re-aim | `pkg/sim/creaturecast.go` walkApproach | the former `reaimCastWalk` body, taken where the row has no pursuit entry at a unit |
| game profile | `pkg/sim/gameprofile.go` newGameProfile, field `castApproach` | a `castApproachRow` in place of the body selector; the zero row is the second game's, `firstGameCastApproach` the first's |
| movement step | `pkg/sim/step.go` stepWorld | unchanged: reaches the game only through castApproachEntry |

No second builder was added.

## Proof

| test | rules |
|---|---|
| `TestEachGameBuildsItsCastApproachRow` | 1, 2, 3, 4 |
| `TestTheCastApproachIsOneBodyOverARow` | 5 |
| pkg/sim `castapproach_test.go`, `castpursuitentry_test.go` (19 tests, unchanged) | 1, 2, 3 |
| pkg/game `castpursuitentry_test.go`, `castapproach_mover_test.go`, `castflight_test.go`, `pursuitmover_test.go` | 1, 2 |
| `TestWalkingManualBookCastSAVRetention`, the 351 pkg/sim tests whose names hold Cast, Approach or Pursu, unchanged | 1, 2, 3, 4 |

Release tests at the release: `TestReleasePlayerCastApproachSaveColdLoad`, `TestReleaseCreatureArmedCastSaveColdLoad`.

## Open debt

- DIV-5847: the creature cast approach as a pending kind, out of scope here.
- Owner-accepted, no debt: DIV-5847.
