# Divergences: general

State: owner accepted. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7192 | inventory / a sack picked up into a full pack | Owner (board): keep as built | `R2-ENGINE-4561` (High / Medium), `R2-ENGINE-4571` (Medium): at 1024 or more pack entries the gold is given, the merge refuses, the sack is deleted and its items are unreachable. First game: no claim read | The items stay with the unit (`pkg/sim/sackpickup.go`) | DEVIATION | A fault of the original that loses items | None | ACCEPTED |
| DIV-7193 | client / hero figure after a direct change of armour | Owner (board): keep as built | `R2-ENGINE-4911` (High / Medium; what is seen in play is Medium): the figure is chosen by ROM1's selector, and a change of the armour material alone does not reload it; the old figure stays until the weapon or shield changes or the slot is emptied. First game: the reload rule is not read | The figure follows the worn armour at once, in both games: on a mission, in the Shop and in the Inn. All three are composed by `composeFigure` from what is worn | DEVIATION | A fault of the original: the figure shows armour that is no longer worn | None | ACCEPTED |
