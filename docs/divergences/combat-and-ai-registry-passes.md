# Divergences -- Combat and AI -- registry slots and passes

Part of the split described in `docs/DIVERGENCES.md`: read that file first for what a row means, what each column holds, and how a row is found.

## Authored where research is silent

No claim answers the question, so the implementation authored one.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5367 | AI / the per-actor slot 0x17 and its sight store | Owner: one order, group and AI machine per game; every row built or in the ledger | `AI-903` (High store, Medium that no other write exists), `AI-906`, `AI-912` (High / Medium): `R0146`, slot 0x17 of the per-actor machine, stores 5 into `actor+0xa5` and `+0x12c` when word `+0xe` is 0x18; the one immediate writer of slot 0x17 has no direct call, jump or absolute reference; whether it runs and what 0x18 means are Unknown | The per-actor machine has no slot 0x17; a member's sight and reach stay as its row and equipment set them | UNKNOWN | A computed route to the writer is not excluded and the word value 0x18 has no known meaning | A breakpoint at the writer over one full mission, or a SAVE of a Guard member after it fires (`AI-912`) | OPEN |
| DIV-5368 | AI / a second group pass from the profiling loop | Owner: one order, group and AI machine per game; every row built or in the ledger | `AI-702`, `AI-904` (High / Medium): the AI driver has two direct call sites, the counter route that runs one pass per 16 ticks at phase 6 and a thread loop with no modulo whose launcher no rel32 site targets; whether a computed address reaches the loop is Unknown | Each Group runs one pass per 16 ticks at phase 6 and no other (`runNativeTickPhase`, `beginSessionTick`) | UNKNOWN | A computed call to the launcher is not excluded | A breakpoint on the launcher during one full mission of the original in any mode (`AI-904`) | OPEN |
| DIV-5417 | AI / a second-game map unit whose owner the map's roster lacks | Owner: as the first game when the second game has no evidence | `AI-476` (High) is a first-game fact; research has no second-game start path for such a record | The second game's mission start withdraws such a unit as the first game's does (`DIV-2897`) | UNKNOWN | No second-game evidence; the second game follows the first | A second-game spawner read that shows what a record with an unmatched owner does |  OPEN |
