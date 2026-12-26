# Divergences: client

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-4638 | rendering / palette inputs, local light and device output | One frame palette and indexed blit builder for both games | `R2-ENGINE-784`, `R2-ENGINE-5310`, `R2-ENGINE-5374`, `R2-ENGINE-5940`, `R2-ENGINE-7568` (Medium, one EN launch). The petrified hero used grey entry 16 at row 3 by day, 4 at dusk and 0 under the pointer. The cell light can lower the row. The run did not match every pixel under Shield. Other palette inputs and device output remain partial (`R2-ENGINE-956`, `R2-ENGINE-957`, `R2-ENGINE-958`, `PAL-RULE-021`) | `ownerFrame` greys the untinted palette. `drawPlaneSprite` uses the ambient row (3 by day, 4 when ambient is 16 to 19) and 0 under the pointer. Local spell light scales brightness after row selection | UNKNOWN | The three observed rows are available. Brightness scaling may give different colours from a lower palette row under local light. Other palette inputs and final device RGB remain unverified | Compare the local light and device output with the original palette words on the same frame and trace the remaining palette inputs | OPEN |
