# Divergences: campaign and town

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1463 | town shop / a Shift drag moves the whole stack | The owner queued tester remark 21: a group of items cannot be sold (dragged) with Shift, while the original sold a whole group, such as 11 pairs of boots or 11 bows, at once («Важно! Нельзя продавать (перетаскивать) группу предметов с помощью Shift. Раньше можно было скопом продать 11 пар сапогов или луков.») | First game: `SHOP-225` (High): the first drag move from a shop grid reads the Shift latch and takes 1, or the whole count with it. Second game: `R2-ENGINE-5586` (High / Medium) states that a drag of the shop's coin takes 1, or all with Shift; no claim states when an item's drag there reads Shift | First game: the level is taken at the move that lifts the item (`ShiftAtLift`): the whole stack with Shift (DIV-047), one unit without. Second game: the level is read at the release | UNKNOWN | The owner's report is built in both games; the second game's moment is not read | When the second game's shop drag of an item reads Shift: at the press, at the first move, or at the release | OPEN |
