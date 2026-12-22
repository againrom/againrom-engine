# Lockstep turns schedule commands at fixed tick budgets and check world hashes

## Result

A single-player game plays with the same tick rate and immediate command response as before, because two turns of input
delay would be visible to a solo player. When a map session enters lockstep mode, the simulation advances in fixed
four-tick turns, commands issued during a turn apply at the start of the turn two ahead, and no turn starts until every
human player's packet for that turn has arrived. An in-process deterministic loopback transport carries one packet type
between peers and compares their world digests every eight turns, reporting the first turn boundary that disagrees.

## Authority

- Owner: epic «Игра вдвоём» step 3: four-tick turns, N+2 command stamping, loopback transport, K=8 hash checks, and
  schedule-driven pacing in lockstep mode while keeping single-player pacing unchanged.

## Rules

1. A lockstep turn runs a fixed budget of four world ticks.
2. A command issued during turn N is stamped to apply at the start of turn N+2.
3. A turn starts only when every human player's packet for it is present; empty packets count, computer slots do not.
4. One packet type and transport interface carry commands; loopback delivers them deterministically with distinct tags.
5. Every eight turns each peer records the world digest at the boundary; loopback reports the first differing turn.
6. In lockstep mode frame ticks come from ready turns, not wall time; wall time only decides when to try the next turn.
7. Single-player sessions stay on the immediate pacing and command path with no added delay and unchanged hashes.

## Code

| kind | its one builder | change |
|---|---|---|
| human-owner list | `World.HumanOwners` in `pkg/sim/playerparticipants.go` | ascending slots from `World.HumanOwner` |
| turn packet and transport | `TurnPacket`, `TurnTransport`, `LoopbackTransport` in `pkg/game/lockstep.go` | one packet type, one transport interface, deterministic loopback |
| turn-boundary hash ledger | `turnHashLedger` in `pkg/game/lockstep.go` | compares K=8 boundary `World.Hash()` digests and keeps the first mismatch |
| lockstep queue wrapper | `turnSchedule` and `mapWorld.tryLockstepTurn` in `pkg/game/lockstep.go` | wraps `mapWorld.pending` and `tickStep`, no second command path |
| map pacing and pickup | `mapWorld.paceTo`, `deterministicFrame`, `pickUpUnderfoot` in `pkg/game/world.go` | lockstep delegates to schedule; single-player path untouched |

## Proof

| test | rules |
|---|---|
| `TestLockstepTwoLoopbackPlayersStayHashEqual` | 1, 2, 3, 4, 5, 6, 7 |
| `TestLockstepReportsFirstDivergedTurn` | 1, 3, 5 |
| the existing `pkg/game` Session, Pace, Tick, Shop, Inn and Pickup tests | 7 |

Release tests at the release: none.

## Open debt

- Single-player play stays on the immediate `paceTo` path without lockstep attached because two turns (8 ticks) of
  delay would show; the schedule runs when a session attaches lockstep (multi-human sessions or tests).
- Two-machine networking, the host/join screen and per-player Shop/Inn pages wait for later steps of the epic.
- No divergence row: ROM1 single-player behaviour and hashes are unchanged (DIV-6460 to DIV-6464 unused).
