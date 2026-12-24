# Divergences: inventory

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7183 | inventory / hover over a worn item that others cover | - | `HERO-FIGURE-057` (High, first game): the doll's second picture holds one byte per pixel, the item painted last; a fully covered item has no pixel. The second game's rule is not read | The hover map gives each worn item at least one pixel of its own, so a covered ring still shows its hint (`figureSlotCoverage.hoverMask`), in both games. The click map is the original's (`DIV-085`) | DEVIATION | A deliberate help to find a covered item | An owner word to follow the original | OPEN |
