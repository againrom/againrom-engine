# Divergences: client

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7543 | client / the pointer over the open pack and book, second game | - | First game: `AI-CURSOR-230` (High): the open pack and book show their own pointer, not the edge arrow. Second game: not read | The second game keeps the edge arrow over the open pack and book (`PointerKeys.EdgeOverPanels`). The first game follows its claim | UNKNOWN | Only the first game is read | A reading of the second game's pointer over the pack and the book | OPEN |
| DIV-7549 | map view, second game / the second sprite sheet of an invisible unit | - | `HERO-APPEAR-056`, `HERO-FIGURE-062`, first game: the invisibility effect skips the second sheet. No claim for the second game | An invisible unit has no smoothing rim in either game (`spritePair`) | UNKNOWN | One builder draws both games | A reading of the second game's draw of the second sheet | OPEN |
