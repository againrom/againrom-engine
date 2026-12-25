# Divergences: town

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-865 | town ambience / stationary selector16 and lifecycle policy | — | `TOWN-399` and `TOWN-418`: each pointer message over the statue arms the stars. `TOWN-750` (High / Medium): no message arrives after a room closes until the mouse moves. Whether a pointer at rest on the statue brings further messages is not measured. `TOWN-419`, amended by an EN run: the stars ran once for the first message and took one step for each later one | Each move over the statue arms the stars; a pointer at rest on it arms nothing (`waits-for-move`) | UNKNOWN | The stars take one step for each of the few late messages seen in a run, which the build does not have | A run that reads where the late messages come from | OPEN |
| DIV-7551 | town shop / the place a thing takes when let go on the pack strip off its cells | - | `SHOP-204` (High / Medium): the strip takes a release anywhere in its rectangle and the cells alone give the insertion index; no card states the index of a release off them | A pack item and a thing from the figure go to the end of the pack (`packDropStack`, `packWornPlace`); a thing from the table goes back as from a cell | UNKNOWN | The index is not read | A reading of the strip's release off its cells | OPEN |
