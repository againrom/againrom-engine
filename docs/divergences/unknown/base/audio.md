# Divergences: audio

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-506 | audio / mission ambient source projection and entry clock | Join all current ambient requests to shared delivery. | `VIDEO-SFX-090`, `VIDEO-SFX-091` give the scan, the weights and the due call. `ANIM-448` (High), `R2-ENGINE-5553` (High; Medium for a LOAD): the timer starts at 0 with the program's map view, so only the first map of a run calls at once; the view lives on through missions and LOADs (`ANIM-435`, High / Medium), so the running delay goes on | The scan, the weights and each game's delay follow the claims. The timer starts at 0 with every opened map | UNKNOWN | Here a bird calls at the start of each mission and after each LOAD | One ambient deadline kept for the whole run of the program | OPEN |
