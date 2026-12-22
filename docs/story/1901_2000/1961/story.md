# Each player has their own Shop, Inn and inventory page while the world runs on

## Result

Two players on one map each keep their own Shop page, Inn marks and inventory page, and the map keeps running for
the other player while one of them reads a page. A shop trade, a wear, a settle, opening the Inn and taking or
choosing a quest are commands stamped by the turn schedule, so both worlds stay equal and a stale gesture is refused
without a duplicate item or lost gold. A single-player game keeps its immediate command path and its hashes.

## Authority

- Owner: epic «Игра вдвоём» step 4: own Shop, Inn and inventory pages per player, page gestures as stamped commands.

## Rules

1. Each player's Shop stock and visit, Inn marks, and inventory subject and trackers live in that slot's page state.
2. Inn open, quest take or reward, trade, wear and settle are commands on the pending queue, stamped in lockstep.
3. An open page holds no shared world state: the other player's units, shop refills and Inn offers keep running.
4. A changed page refreshes from the world and refuses a stale gesture, without a duplicate item or lost gold.
5. A deal or wear carries the hero state it was computed against and is refused if that state changed before it applied.
6. Single-player pages keep the immediate path and single-player hashes do not change.

## Code

| kind | its one builder | change |
|---|---|---|
| page state | `playerPage` and `mapWorld.pages` in `pkg/game/world.go` | per-slot Shop, Inn and inventory state; local page embedded |
| page command queue | `mapWorld.pending` and `sim.StepReportedDeals` in `pkg/sim/pagecommand.go` | deal lists and guards travel with the turn packet |
| page gestures | `heldcommands.go`, `missionshop.go`, `innquestpage.go` | gestures queue commands; refresh and stale checks |
| lockstep stamping | `turnSchedule` in `pkg/game/lockstep.go` | page commands and deal lists stamped by the schedule |

## Proof

| test | rules |
|---|---|
| `TestLockstepPagesKeepPerPlayerStateAndRefuseTheSecondBuy` | 1, 2, 3, 5, 6 |
| `TestLockstepStaleGestureIsRefusedWithoutDuplicatingOrLosingGold` | 4, 5 |
| `TestLockstepTwoLoopbackPlayersStayHashEqual` | 2, 6 |
| the existing Shop, Inn, Inventory and Pickup tests | 1, 2, 3, 4, 6 |

Release tests at the release: none.

## Open debt

- The deal lists travel in the turn packet on the loopback transport; the two-machine wire format waits for step 5.
- The inventory fallback weapon still uses the restore door directly until a command carries its item weight.
- No divergence row: ROM1 behaviour and single-player hashes are unchanged (DIV-6481 to DIV-6485 unused).

