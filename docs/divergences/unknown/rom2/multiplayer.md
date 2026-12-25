# Divergences: multiplayer

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7556 | ROM2 magic / Poison Cloud of a blessed mage in deathmatch and teamplay | - | `R2-ENGINE-4264` (High for the RU server instructions, Medium for the meaning of the caster's bit): the apply of the cast multiplies the P/45 + 1 factor of Poison Cloud by 4.0; EN `allods2.exe` holds neither deathmatch nor teamplay, and no EN server is read | A blessed caster's factor is four times as large, under the Russian rules alone (`sessionBlessRules`). The Bless is read when the cloud lays its poison on a unit, as a damage area reads it, not once at the cast | UNKNOWN | The English edition has none of the session's Bless rules; the cloud holds no number of its own from the cast | A read of an English server, or a report of a cloud that outlasts the Bless | OPEN |
