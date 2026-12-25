# Divergences: magic

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7544 | magic / steam over burning water with Dynamic lighting off | - | First game: `MAGIC-273`, `MAGIC-948` (High): the option off skips the steam. Second game: whether its option gates the steam is not read | The second game draws the steam with the option off, as before | UNKNOWN | Only the first game is read | A reading of the second game's paint of burning water | OPEN |
