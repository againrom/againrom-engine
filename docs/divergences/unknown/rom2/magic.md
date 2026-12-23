# Divergences: magic

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3101 | ROM2 magic / the chain arm's counter start without a target unit | Owner: in the second game a spell shows and sounds as the original's instead of borrowing the first-game row with the same id | `R2-ENGINE-4705` (High): the 0x8b arm starts its effect at counter -1. `R2-ENGINE-5719` (High): without a target the arm of the eleven following pictures writes nothing; place and frame stay, the counter goes up and the lifetime down. The counter the non-unit chain arm stores for picture 30 is unread | The eleven pictures keep their place and frame without a target while the counter goes on (matched). The chain of a script cast starts at counter -1 | UNKNOWN | The client arm for a caster that is no unit is unread | A read of the client arm that builds picture 30 for a caster that is no unit | OPEN |
