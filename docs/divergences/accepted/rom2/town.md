# Divergences: town

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7345 | ROM2 shops / the shelf place of a weapon row a mod adds | - | `R2-ENGINE-798` (High / Medium): the weapon group is read off the row number; rows outside 1 to 12 and 15 to 22 stand in the last group. `R2-ASSET-320`: the game ships 27 weapon rows, so it has no group for a row past them | A weapon row past 27 stands with the kind its attack type names, by the rule of the first game (`DIV-4164`); the shipped rows keep the group of their number. Both games ask `data.WeaponShelfGroup` | DEVIATION | The original has no such row. A sword a mod adds belongs with the swords in both games | None | ACCEPTED |
