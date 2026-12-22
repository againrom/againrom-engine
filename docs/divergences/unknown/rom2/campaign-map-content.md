# Divergences: campaign map content

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6397 | ROM2 map inns / reward bag class filter | Owner: «воину всякие шапки и посохи сыпятся» | `R2-ENGINE-4468` and `R2-ENGINE-3970` (High / Medium): a generated item enters the reward bag only when parameter 15 of its row AND the class bit (1 fighter, 2 mage) is not 0; the rest are deleted. The row accessor returns element 15 of the row (`R2-ENGINE-940`) | Each bag draw passes use 1 for a fighter's main hero and 2 for a mage's; `DeathItems` keeps every generated item whose row parameter 15 holds one of its bits: an equipment row's use word, a MagicItems row's parameter 15 and a Spells row's parameter 15, on the same draws; a row without column 15 passes (`usableBy`, `preparePrizes`, `TestDeathItemsKeepOnlyTheVisitorsClass`) | UNKNOWN | Equipment follows the rule. Rows of MagicItems have no column 15, so whether a potion or a scroll can stand in the bags depends on what element 15 of such a row holds; the engine lets it pass | Element 15 of a MagicItems row and of a Spells row as the accessor returns it | OPEN |
