# Divergences: magic casting

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3682 | magic / an approach whose target dies or leaves | - | `MAGIC-541` (Medium): a kind-8 cast at a dead unit, or at one taken off the map, goes on; a distant one is approached and the order stays. `AI-1599` (High / Medium): no routine clears the target word when the target dies, is torn down or leaves the map. `MAGIC-872` (High / Medium): a spell acts on a body as on a living unit, except Heal and Drain Life at health -10 or below | The caster walks on toward a dead target and casts at its body until the body's teardown (`spellOrderable`, `untornActor`). When the body is torn down, or when a script takes the target off the map (`approachTargetGone`), the cast ends unpaid and the caster stands | UNKNOWN | Static claims give an order that stays; what a cast does at a torn-down target is Unknown (`MAGIC-541`) | Run, first game: a book cast at a far unit whose health is written to -30 more than one death countdown before the caster arrives, and one at a unit a script takes off the map; log `ord+0x08`, `ord+0x28`, action and mana until the order ends | OPEN |
