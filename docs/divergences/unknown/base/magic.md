# Divergences: magic

State: unknown. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5606 | magic / casting from a packed weapon | Follow the spell item rules in both games | `ITEM-365` and `R2-ENGINE-4318` establish that the server admits an item with a spell first. `ITEM-394` and `R2-ENGINE-4707` confirm the loss without a cast for a scroll with a spell second. The first game run used a unit target | The pack arms only scrolls. A click on a weapon equips it. The simulation admits a spell first on either item. A spell second on a scroll arms the cursor and costs one scroll on a valid click without starting a cast | UNKNOWN | The client offer for a weapon with a spell first remains uncertain. A scroll without a spell whose other effects cannot be used as a potion is refused | Observe pack use of such a weapon and a scroll with an unsupported effect in each game | OPEN |
