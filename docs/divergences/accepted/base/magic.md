# Divergences: magic

State: accepted, open to change. Game: both games. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5606 | magic / a scroll with no spell among its effects, used from the pack | - | `ITEM-570`, `ITEM-572`, `ITEM-365`, `ITEM-394`, `R2-ENGINE-4318`, `R2-ENGINE-4707` (High for the pack's test, Medium for the click): a weapon with a spell is put on and never aimed, in both games. The first game uses up a scroll with no spell and gives its effects to the user, whatever they are. The second game's scroll rows aim even with no spell; the target test then follows the place last chosen in the book | A weapon with a spell is put on. A scroll with no spell gives its effects as a potion does; an effect outside the vocabulary of `usableEffects` refuses the whole scroll and keeps it | DEVIATION | A scroll a map maker wrote is not lost for nothing | A mod needs such a scroll | ACCEPTED |
