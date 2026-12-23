# Divergences: town

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-4164 | town shop / shelf order remainder: equal elements, the weapon row group and the fighter flag | Hotfix brief: where `SHOP-154` fixes the shelf order by its four keys take it; where it leaves equal prices to an unstable sort keep the stable order | `SHOP-154` (High / Medium) and `SHOP-260` (High): a shelf is sorted by flag bit `0x2`, kind, the weapon's row group and price, with an unstable order of equals. `ITEM-SUIT-035` (High): an armour's display sets that bit from `sutableFor` bit `0x1`. No claim says whether a shield's and a weapon's display do | `shopSortShelf` sorts stably by those keys and sets the bit for armours, shields and weapons alike. Elements equal on all keys keep their draw order, and a mod's added weapon row stands with its attack kind | DEVIATION | If the original leaves the bit clear on shields and weapons, their order on the shelf differs here. The stable order of equals keeps a shelf reproducible from its seed | A claim on the shield's and the weapon's display flags | OPEN |
