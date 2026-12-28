# Divergences: multiplayer

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7278 | second game roots / a character file whose spell mask is zero | - | `R2-SESSION-517` (High / Medium), `R2-ENGINE-2630` (High / Medium): the server's load of a hero with a mana maximum above 0 replaces his book and adds the spells of bits 1 to 29 of section E +0x18; a mask of zero leaves the book empty. The server's writer sets a bit for each spell of the book | The mask is written and read as the original's (`secondCharacterRecord`, `secondStoredCharacter`). A mage whose mask is zero gets his start row's spells and not an empty book | DEVIATION | The engine's own files up to version 0.178.150 hold zero there, whatever the hero had learned. An empty book would take his start spells too, and nothing in the file tells such a hero from one who knows no spell | No file of those versions is in use | OPEN |
