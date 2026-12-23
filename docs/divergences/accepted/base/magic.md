# Divergences: magic

State: accepted, open to change. Game: both games. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6967 | magic / a paid book cast that then does nothing | - | `MAGIC-540` (High / Medium): the application's result is not tested and every path of the release enters recovery. `MAGIC-406` (High / Medium): the mana is taken before the wind-up, and a refusal at the release goes on to recovery | A book cast whose application is refused after the payment leaves the caster free at once; only a cast that does something is followed by the recovery | FIDELITY-DEBT | The recovery hangs on the applied cast in the engine, and to move it changes when every caster acts again | The build of the recovery on every release, with the records of the casts moved once | OPEN |
