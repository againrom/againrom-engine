# Divergences: campaign world map

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3704 | map view / delayed damage delivery timing | Merge by the raw tick and keep the original nominal speed table | `SESS-261` (High; Medium for the order): a damage number's record is keyed by the victim and the last tick message; the receipt time sets only how long it shows. How late or lost messages and a pause change the numbers is not seen | A number shows for 1000 ms from its receipt; a number that comes late starts one drift step further for each later tick; a pause keeps its time | UNKNOWN | The drift of a late number and its life under a pause are the engine's own | Run, first game, a network game over a link with delay: strike a foe, compare the numbers' place and time on both screens, pause once | OPEN |
